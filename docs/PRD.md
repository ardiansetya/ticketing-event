# PRD: TiketKu, Sistem Pemesanan Tiket Event

Sumber asli: `PRD.pdf` (Nov 28, 2026). Dokumen ini adalah salinan markdown untuk konteks AI coding.

## Ringkasan & Tujuan

TiketKu adalah aplikasi pemesanan tiket event (konser, seminar) dengan stok kursi terbatas. Saat "war tiket", ribuan user bisa membeli tiket di waktu yang sama. Dibangun dengan Next.js (frontend), Go (microservices), dan RabbitMQ (message broker). Pemesanan, pembayaran, dan notifikasi diproses asinkron lewat event.

Tujuan utama: belajar. Setiap fitur dipilih karena mengajarkan satu konsep message broker.

Tujuan belajar:
- Paham producer, consumer, exchange, queue, dan routing key di RabbitMQ
- Menerapkan ack/nack, retry dengan delay, dan Dead Letter Queue (DLQ)
- Menjamin idempotency sehingga pesan duplikat tidak menyebabkan double order
- Menerapkan Outbox pattern dan Saga (choreography) untuk transaksi lintas service
- Mengirim update real-time ke browser lewat SSE

Non-goals: payment gateway sungguhan (mock), Kubernetes/cloud (cukup Docker Compose), aplikasi mobile, multi-bahasa, panel admin kompleks, Kafka/NATS (bonus).

## User Stories

P0 = wajib MVP, P1 = setelah MVP, P2 = bonus.

| ID | Sebagai | Saya ingin | Supaya | Prioritas |
|---|---|---|---|---|
| US-01 | Pembeli | daftar dan login dengan email | bisa membeli tiket | P0 |
| US-02 | Pembeli | melihat daftar event beserta sisa kuotanya | tahu event mana yang masih tersedia | P0 |
| US-03 | Pembeli | memesan 1-4 tiket untuk satu event | mendapatkan kursi | P0 |
| US-04 | Pembeli | melihat status pesanan berubah secara real-time | tidak perlu refresh halaman | P0 |
| US-05 | Pembeli | membayar (simulasi) dalam 10 menit | pesanan terkonfirmasi | P0 |
| US-06 | Pembeli | menerima e-ticket berisi QR code lewat email | punya bukti masuk event | P1 |
| US-07 | Pembeli | stok dikembalikan otomatis jika saya tidak membayar | kursi tidak terkunci selamanya | P0 |
| US-08 | Organizer | membuat event dengan nama, tanggal, harga, dan kuota | bisa menjual tiket | P0 |
| US-09 | Organizer | melihat dashboard penjualan secara live | memantau performa event | P1 |
| US-10 | Developer | melihat pesan yang gagal di DLQ dan me-replay-nya | bisa debugging | P1 |

## Requirement Fungsional

1 frontend dan service Go. Tiap service punya schema DB sendiri dan hanya berkomunikasi lewat REST (sinkron) atau RabbitMQ (asinkron).

**Frontend (Next.js)**
- FR-FE-1: Halaman `/`, `/events/[id]`, `/checkout/[orderId]`, `/orders`, `/login`, `/register`, `/organizer/dashboard`
- FR-FE-2: Status order di `/checkout/[orderId]` update real-time via SSE (`PENDING` → `RESERVED` → `PAID`/`EXPIRED`/`FAILED`)
- FR-FE-3: Countdown 10 menit untuk batas waktu pembayaran
- FR-FE-4: Tombol "Bayar" yang memanggil mock payment, dengan pilihan simulasi sukses atau gagal

**Gateway / BFF (Go)**
- FR-GW-1: Autentikasi JWT (access token 15 menit, refresh token 7 hari)
- FR-GW-2: Rate limit 10 request/detik per user untuk endpoint order (Redis)
- FR-GW-3: Endpoint SSE `/api/stream/orders/{id}` yang subscribe ke event order

**Event Service**
- FR-EV-1: CRUD event (khusus organizer)
- FR-EV-2: Menyimpan kuota total dan sisa kuota

**Order Service**
- FR-OR-1: `POST /orders` wajib header `Idempotency-Key`; request dengan key yang sama mengembalikan order yang sama
- FR-OR-2: Mengunci stok secara atomik di Redis (`DECRBY` + Lua script) sehingga tidak terjadi oversell
- FR-OR-3: Menyimpan order beserta event ke tabel `outbox` dalam 1 transaksi DB; relay worker mem-publish isi outbox ke RabbitMQ
- FR-OR-4: Order yang tidak dibayar dalam 10 menit menjadi `EXPIRED` dan stoknya dikembalikan (delayed message/TTL + DLX)
- FR-OR-5: Consume `payment.succeeded` / `payment.failed` untuk mengubah status order

**Payment Service (mock)**
- FR-PY-1: `POST /payments` mensimulasikan pembayaran dengan delay 1-3 detik; `?fail=true` memaksa gagal
- FR-PY-2: Publish `payment.succeeded` atau `payment.failed`
- FR-PY-3: Idempotent per `order_id` (satu order hanya bisa dibayar sekali)

**Notification Service**
- FR-NT-1: Consume `order.paid`, generate QR code, kirim email lewat Mailpit (SMTP lokal)
- FR-NT-2: Retry maksimal 3 kali dengan delay 5s, 30s, 2m; setelah itu pesan masuk DLQ

**Analytics Service (P1)**
- FR-AN-1: Consume semua event `order.*` dan simpan agregat penjualan per event
- FR-AN-2: Endpoint untuk dashboard organizer

## Arsitektur

Frontend hanya bicara ke Gateway. Gateway memanggil service lewat REST; alur order → payment → notifikasi berjalan asinkron lewat RabbitMQ. Setiap service menyimpan data di PostgreSQL 17 (schema sendiri). Semua komponen berjalan di Docker Compose.

Alur utama (happy path):
1. Web memanggil `POST /api/orders`; Order mengunci stok di Redis, menyimpan order + outbox, membalas `202`.
2. Relay outbox mem-publish `order.created` dan `order.expire_check` (delay 10 menit).
3. User klik Bayar; Payment mem-publish `payment.succeeded`.
4. Order consume event tersebut, status menjadi `PAID`, publish `order.paid`.
5. Notification mengirim e-ticket; Analytics mencatat penjualan; Gateway meneruskan status ke browser via SSE.

## Event Catalog (RabbitMQ)

Semua event di-publish ke satu topic exchange `tiketku.events` (durable). Tiap consumer punya queue sendiri. Pesan persistent (`delivery_mode=2`), consumer manual ack dengan `prefetch=10`.

| Routing key | Producer | Consumer (queue) | Keterangan |
|---|---|---|---|
| `order.created` | Order | `analytics.order` | Order dibuat, stok sudah dikunci |
| `order.expire_check` | Order | `order.expire.delay` → DLX → `order.expire` | Delayed message dengan TTL 10 menit |
| `order.paid` | Order | `notification.order_paid`, `analytics.order` | Fan-out ke 2 consumer |
| `order.expired` | Order | `event.stock_release`, `analytics.order` | Stok dikembalikan |
| `order.cancelled` | Order | `event.stock_release`, `analytics.order` | Kompensasi saga |
| `payment.succeeded` | Payment | `order.payment_result` | Order menjadi `PAID` |
| `payment.failed` | Payment | `order.payment_result` | Order menjadi `FAILED`, stok dikembalikan |
| `notification.sent` | Notification | `analytics.notification` | P1 |

Envelope:

```json
{
  "event_id": "0193f1c2-...",
  "event_type": "order.paid",
  "occurred_at": "2026-11-28T10:00:00Z",
  "correlation_id": "order-uuid",
  "version": 1,
  "data": { "order_id": "...", "user_id": "...", "event_id": "...", "qty": 2, "amount": 300000 }
}
```

**Retry & DLQ**: tiap queue punya pasangan `<queue>.retry` (TTL) dan `<queue>.dlq`. Jika gagal, consumer `nack` lalu publish ulang ke `.retry` dengan header `x-retry-count`. Setelah 3 kali retry, pesan dipindah ke `.dlq`. CLI `make replay-dlq QUEUE=notification.order_paid` untuk replay.

**Idempotency consumer**: tabel `processed_events(event_id, consumer, processed_at)` di DB tiap service. Insert `event_id` dalam transaksi yang sama dengan efek bisnisnya; jika conflict, pesan di-skip lalu di-ack.

## Data Model

Satu instance PostgreSQL dengan schema per service (`auth`, `event`, `orders`, `payment`, `notif`, `analytics`). Tidak ada join lintas schema.

```sql
-- auth
users(id uuid pk, email text unique, password_hash text, role text check (role in ('buyer','organizer')), created_at timestamptz)
-- event
events(id uuid pk, organizer_id uuid, name text, venue text, starts_at timestamptz, price bigint, quota int, remaining int, created_at timestamptz)
-- orders
orders(id uuid pk, user_id uuid, event_id uuid, qty int, amount bigint, status text, idempotency_key text unique, expires_at timestamptz, created_at timestamptz, updated_at timestamptz)
outbox(id uuid pk, aggregate_id uuid, event_type text, payload jsonb, created_at timestamptz, published_at timestamptz null)
processed_events(event_id uuid, consumer text, processed_at timestamptz, primary key (event_id, consumer))
-- payment
payments(id uuid pk, order_id uuid unique, amount bigint, status text, created_at timestamptz)
-- notif
notifications(id uuid pk, order_id uuid, channel text, status text, attempts int, last_error text, created_at timestamptz)
```

Status order: `PENDING` → `RESERVED` → `PAID` | `FAILED` | `EXPIRED`. Harga dalam rupiah sebagai integer (`bigint`).

## REST API (via Gateway, prefix `/api`)

| Method | Path | Auth | Keterangan |
|---|---|---|---|
| POST | `/auth/register` | - | Daftar user |
| POST | `/auth/login` | - | Mengembalikan access + refresh token |
| POST | `/auth/refresh` | refresh | Token baru |
| GET | `/events` | - | List event + sisa kuota (`?page=&limit=`) |
| GET | `/events/{id}` | - | Detail event |
| POST | `/events` | organizer | Buat event |
| POST | `/orders` | buyer | Header `Idempotency-Key`; body `{event_id, qty}`; respon `202 Accepted` + `order_id` |
| GET | `/orders` | buyer | Riwayat order user |
| GET | `/orders/{id}` | buyer | Detail + status |
| GET | `/stream/orders/{id}` | buyer | SSE stream status order |
| POST | `/payments` | buyer | Body `{order_id}`; `?fail=true` untuk simulasi gagal |
| GET | `/organizer/stats/{eventId}` | organizer | Agregat penjualan (P1) |

Format error seragam: `{"error": {"code": "STOCK_NOT_ENOUGH", "message": "..."}}`.

## Requirement Non-Fungsional

| Aspek | Target |
|---|---|
| Konsistensi stok | 0 oversell pada load test 2.000 virtual user (k6) untuk event berkuota 500 |
| Latensi | `POST /orders` p95 < 200 ms |
| Durabilitas | Exchange/queue durable, pesan persistent; tidak ada event hilang saat RabbitMQ di-restart |
| Idempotency | Mengirim ulang pesan yang sama 5 kali tetap menghasilkan 1 efek bisnis |
| Observability | Log JSON (`slog`) dengan `correlation_id`; `/healthz` dan `/metrics` (Prometheus) di tiap service |
| Graceful shutdown | Saat SIGTERM, consumer berhenti mengambil pesan, menyelesaikan pesan in-flight, lalu menutup koneksi |
| Keamanan | Password bcrypt; JWT secret dari env; validasi input di semua endpoint |
| Testing | Unit test logic domain; integration test dengan testcontainers; coverage domain ≥ 70% |
| Local dev | `make up` menyalakan semua service lewat Docker Compose dalam < 2 menit |

## Struktur Repo

```
tiketku/
├── fe/                      # Next.js 15 (App Router, TypeScript)
├── be/                      # semua kode Go
│   ├── gateway/ auth/ event/ order/ payment/ notification/ analytics/
│   │   ├── cmd/server/main.go
│   │   ├── internal/{config,model,dto,repository,service,controller,consumer,middleware,router}
│   │   ├── db/migrations/   # golang-migrate (SQL)
│   │   └── go.mod
│   ├── pkg/                 # shared: broker/, events/, logger/
│   └── go.work
├── deploy/docker-compose.yml
├── loadtest/k6/
├── docs/PRD.md
├── Makefile
└── CLAUDE.md
```

Tech stack: Go 1.23+, gin, gorm + gorm.io/driver/postgres, golang-migrate (SQL), rabbitmq/amqp091-go, go-redis/v9, envconfig, log/slog. Next.js 15, TypeScript strict, Tailwind, shadcn/ui, TanStack Query, Zod. RabbitMQ 4.x (`rabbitmq:4-management`), PostgreSQL 17, Redis 7.

## Milestone

| Fase | Isi | Checklist |
|---|---|---|
| 0 Fondasi | monorepo, go.work, Makefile (up, down, test, migrate, lint), compose (postgres, redis, rabbitmq, mailpit), `.env.example` | `make up` menyalakan semua container, UI RabbitMQ di `localhost:15672` |
| 1 Auth + Event + FE dasar | be/auth, be/event (Gin + GORM, tanpa RabbitMQ), be/gateway proxy + JWT; FE login, register, list, detail | User bisa register, login, melihat event; organizer bisa membuat event |
| 2 pkg/broker | koneksi auto-reconnect, Publisher (confirms, persistent), Consumer (manual ack, prefetch, graceful shutdown), Declare topology; pkg/events | Publish lalu consume lolos; koneksi pulih setelah RabbitMQ restart |
| 3 Order + Payment + Saga | POST /orders (Idempotency-Key, Lua, order + outbox satu transaksi, relay), payment mock | PAID saat sukses; FAILED + stok kembali saat gagal; RabbitMQ mati saat order dibuat tidak menghilangkan event |
| 4 Expiry | `order.expire.delay` (x-message-ttl) + DLX ke `order.expire`; TTL dari env | Order tidak dibayar menjadi EXPIRED dan stok kembali |
| 5 Notification + Retry + DLQ | QR + email ke Mailpit; retry 5s/30s/2m, `x-retry-count`, `.dlq`; `processed_events`; `make replay-dlq` | Email masuk Mailpit; SMTP mati → retry 3x lalu DLQ; replay berhasil |
| 6 Real-time | SSE di gateway, queue exclusive auto-delete per instance | Status di browser berubah tanpa refresh |
| 7 Hardening | `/metrics`, Grafana, rate limit, k6 2.000 user / kuota 500 | 0 oversell, p95 `POST /orders` < 200 ms |
| 8 Bonus | analytics + dashboard live, Kafka/NATS, deploy VPS | - |

## Acceptance Criteria (MVP)

1. Happy path: login, pesan 2 tiket, bayar, status `PAID` live, email e-ticket masuk Mailpit < 10 detik
2. Payment gagal (`?fail=true`): order `FAILED`, sisa kuota kembali
3. Expiry: order tidak dibayar sampai TTL habis menjadi `EXPIRED`, stok kembali
4. Idempotency request: `POST /orders` 3x dengan key sama → 1 order
5. Idempotency consumer: `order.paid` di-publish ulang manual → email tetap 1 kali
6. Durabilitas: RabbitMQ di-restart di tengah alur, alur selesai tanpa event hilang
7. DLQ: Mailpit mati → retry 3x → `notification.order_paid.dlq`; setelah hidup, `make replay-dlq` mengirim email
8. War tiket: k6 2.000 user untuk kuota 500, tepat 500 terjual, 0 oversell

Pertanyaan terbuka: seat map (default: tanpa), deploy publik (jika ya, Fase 8 VPS wajib).
