# TiketKu

[![CI](https://github.com/ardiansetya/ticketing-event/actions/workflows/ci.yml/badge.svg)](https://github.com/ardiansetya/ticketing-event/actions/workflows/ci.yml)

Sistem pemesanan tiket konser dan seminar untuk kondisi **war tiket**: ribuan orang membeli kursi yang sama di detik yang sama. Dibangun sebagai **7 microservice Go** yang berkomunikasi lewat **RabbitMQ**, dengan frontend **Next.js** yang menampilkan status pesanan secara real-time.

Proyek ini dibuat untuk belajar message broker. Setiap fitur dipilih karena mengajarkan satu konsep: outbox, saga, idempotency, retry bertingkat, DLQ, dan delayed message. Spesifikasi lengkap ada di [`docs/PRD.md`](docs/PRD.md).

![Halaman utama TiketKu](docs/screenshots/home.jpg)

| Checkout dengan status live dan hitung mundur | Dashboard Grafana |
|---|---|
| ![Checkout](docs/screenshots/checkout.jpg) | ![Grafana](docs/screenshots/grafana.jpg) |

## Fitur

**Pembeli**
- Daftar dan masuk dengan email, lalu pesan 1 sampai 4 tiket per event.
- Bayar (simulasi) dalam 10 menit; status pesanan berubah langsung lewat Server-Sent Events tanpa refresh.
- Menerima e-tiket ber-QR code lewat email. Kursi otomatis kembali jika tidak dibayar atau pembayaran gagal.

**Organizer**
- Membuat, mengubah, dan menghapus event (hapus hanya selama belum ada penjualan).
- Dashboard penjualan: kursi terisi, tiket lunas, pendapatan, dan pesanan yang menunggu bayar.

**Sistem**
- Tidak pernah oversell: stok dikunci atomik di Redis dengan Lua script.
- Tidak ada pesanan ganda: setiap `POST /orders` wajib membawa `Idempotency-Key`.
- Tidak ada event yang hilang: order dan event-nya ditulis dalam satu transaksi (outbox), lalu dikirim relay yang menunggu konfirmasi broker.
- Pesan yang gagal diproses dicoba ulang 5 detik, 30 detik, dan 2 menit, lalu masuk DLQ yang bisa di-replay.

## Arsitektur

```mermaid
flowchart LR
    Browser["Browser<br/>Next.js"] -->|REST + SSE| GW[Gateway]
    GW --> AUTH[auth]
    GW --> EV[event]
    GW --> ORD[order]
    GW --> PAY[payment]
    GW --> AN[analytics]
    ORD -->|Lua: kunci stok| REDIS[(Redis)]
    GW -->|rate limit| REDIS
    ORD -->|outbox relay| MQ{{"RabbitMQ<br/>tiketku.events"}}
    PAY -->|payment.*| MQ
    MQ -->|payment.*, order.expire| ORD
    MQ -->|order.created / expired / cancelled| EV
    MQ -->|order.paid| NT[notification]
    MQ -->|order.*, notification.sent| AN
    MQ -->|order.*| GW
    NT -->|e-tiket QR| MAIL[(Mailpit SMTP)]
    AUTH & EV & ORD & PAY & NT & AN --> PG[("PostgreSQL<br/>schema per service")]
```

Frontend hanya bicara ke gateway. Gateway memverifikasi JWT lalu meneruskan request ke service; alur pesanan, pembayaran, dan notifikasi berjalan asinkron lewat satu topic exchange `tiketku.events`. Setiap service punya schema PostgreSQL sendiri dan tidak ada join lintas schema.

**Alur pesanan:**
1. `POST /api/orders` mengunci kursi di Redis, menyimpan order dan event `order.created` + `order.expire_check` ke outbox dalam satu transaksi, lalu membalas `202`.
2. Relay mem-publish isi outbox. `order.expire_check` menunggu di antrean delay (TTL) dan kembali sebagai `order.expire` lewat dead-letter exchange.
3. Pembeli membayar; payment mem-publish `payment.succeeded` atau `payment.failed`.
4. Order menjadi `PAID` (lalu `order.paid` memicu e-tiket) atau `FAILED` (kursi dikembalikan sebagai kompensasi saga). Tanpa pembayaran, order menjadi `EXPIRED` dan kursi kembali.
5. Gateway meneruskan setiap perubahan ke browser lewat SSE.

## Konsep message broker yang diterapkan

| Konsep | Di mana |
|---|---|
| Publisher confirms, pesan persistent | `be/pkg/broker/publisher.go` |
| Manual ack, prefetch, graceful shutdown, auto-reconnect | `be/pkg/broker/consumer.go`, `conn.go` |
| Retry bertingkat (antrean `.retry.1/2/3`) dan DLQ | `be/pkg/broker/consumer.go`, `topology.go` |
| Replay DLQ | `be/pkg/cmd/replay-dlq` |
| Outbox pattern + relay | `be/order/internal/service/relay.go` |
| Saga (choreography) dan kompensasi | `be/order/internal/service/order.go` |
| Delayed message (TTL + DLX) | `be/order/internal/consumer/consumer.go` |
| Idempotent consumer (`processed_events`) | `be/pkg/db/db.go` |
| Fan-out ke SSE per instance (antrean exclusive) | `be/gateway/internal/consumer` |

## Hasil pengujian

- **Load test k6, 2.000 pembeli untuk 500 kursi:** di setiap run tepat 500 order diterima dan 1.500 ditolak karena kuota habis. **0 oversell.**
- **Latensi `POST /orders`** (histogram Prometheus, sisi server): p95 sekitar 45 ms di gateway dan 25 ms di service order. Dari sisi k6, p95 berkisar 191 sampai 342 ms karena k6 dan 14 container berbagi satu VM Docker di laptop; jalankan k6 dari mesin lain untuk angka sisi klien yang bersih.
- **Tes integrasi** memakai container sungguhan (Postgres, Redis, RabbitMQ, Mailpit) lewat testcontainers. Coverage kode domain sekitar 78%.

## Menjalankan secara lokal

Kebutuhan: Docker, Node.js 22 + pnpm. Go 1.26 hanya perlu untuk menjalankan tes.

```bash
# 1. Secret (compose menolak jalan kalau kosong)
cp .env.example .env
#    isi JWT_SECRET (min. 32 karakter) dan GRAFANA_ADMIN_PASSWORD, misalnya dari: openssl rand -hex 32

# 2. Backend + infrastruktur
docker compose --env-file .env -f deploy/docker-compose.yml up -d --build

# 3. Frontend
cd fe
cp .env.example .env.local
pnpm install
pnpm dev
```

Buka <http://localhost:3000>. Akun dev: `pembeli@tiketku.test` dan `organizer@tiketku.test`, password `password123`.

| Layanan | URL |
|---|---|
| Aplikasi | http://localhost:3000 |
| Gateway API | http://localhost:8080/api |
| RabbitMQ UI | http://localhost:15672 (tiketku / tiketku) |
| Mailpit (email e-tiket) | http://localhost:8025 |
| Grafana | http://localhost:3001 (dashboard "TiketKu") |
| Prometheus | http://localhost:9090 |

## Pengujian

```bash
make test        # unit + integration test (butuh Docker)
make cover       # coverage kode domain
make smoke       # cek kontrak API ke stack yang berjalan (kasus expiry butuh ORDER_TTL=30s)
make loadtest    # war tiket: 2.000 pembeli vs 500 kursi
make replay-dlq QUEUE=notification.order_paid
```

Tanpa `make`, jalankan perintah yang sama dari [`Makefile`](Makefile).

## Struktur repo

```
be/          7 service Go + pkg (broker, events, db, httpx, jwtx, testkit), satu go.work
fe/          Next.js 15, Tailwind CSS, shadcn/ui, TanStack Query, Motion, Lenis
deploy/      docker-compose, Prometheus, Grafana
loadtest/k6/ skenario war tiket
docs/        PRD dan screenshot
```

Keputusan desain yang berbeda dari PRD, beserta alasannya, dicatat di [`CLAUDE.md`](CLAUDE.md).

## Stack

Go, Gin, GORM, golang-migrate, amqp091-go, go-redis · RabbitMQ 4, PostgreSQL 17, Redis 7 · Next.js 15, TypeScript, Tailwind CSS v4, shadcn/ui, TanStack Query, Zod, Motion, Lenis · Docker Compose, Prometheus, Grafana, k6, testcontainers
