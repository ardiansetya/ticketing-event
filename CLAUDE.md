# TiketKu

Ticketing app built to learn RabbitMQ. Spec: `docs/PRD.md` (source of truth; update it before changing event names or payloads).

- `fe/`: Next.js 15, talks only to the gateway (`NEXT_PUBLIC_API_URL`, default `http://localhost:8080/api`).
- `be/`: Go workspace (`go.work`): `pkg` (shared) + `gateway auth event order payment notification analytics`.
- `deploy/docker-compose.yml`: postgres 17, redis 7, rabbitmq 4, mailpit, prometheus, grafana, and the Go services (one image, `be/Dockerfile`).
- `loadtest/k6/war.js`: 2,000 buyers vs 500 seats.

## Commands

`make up | down | reset | test | test-unit | cover | lint | migrate | smoke | loadtest | replay-dlq QUEUE=<queue>`.
Compose needs `.env` (copy `.env.example`, set `JWT_SECRET` and `GRAFANA_ADMIN_PASSWORD`); the Makefile passes it with `--env-file`.
Without `make`, run the compose and go commands from the Makefile directly. Frontend: `cd fe && pnpm dev`.

URLs: app `:3000`, gateway `:8080`, RabbitMQ UI `:15672` (tiketku/tiketku), Mailpit `:8025`, Prometheus `:9090`, Grafana `:3001` (dashboard "TiketKu").

Tests: integration tests use `pkg/testkit` (testcontainers: Postgres, Redis, RabbitMQ, Mailpit) and skip with `-short`
or without Docker. Write new service tests against real containers, not mocks of GORM/amqp.

## Rules for AI (from the PRD)

1. One milestone phase at a time; do not touch other services unless asked.
2. Each service follows `cmd/` + `internal/`. Flow: `controller`/`consumer` → `service` → `repository`. Controllers and consumers never call the repository or GORM.
3. All RabbitMQ publish/consume goes through `be/pkg/broker`; never call amqp091 from a service.
4. Event names and payloads match the Event Catalog; change `docs/PRD.md` first.
5. `context.Context` on every I/O function (`db.WithContext(ctx)` in GORM); wrap errors with `fmt.Errorf("...: %w", err)`.
6. Every feature ships with tests; run `make test` before calling it done.
7. Config only from env vars; keep `.env.example` current.
8. Name the reason for every new dependency.
9. GORM structs live only in `internal/model`, used by service + repository. Controllers take and return `dto`; service converts.
10. Order + outbox in one `db.Transaction`. `processed_events` inserts use `clause.OnConflict{DoNothing: true}` and check `RowsAffected` (`pkg/db.MarkProcessed`).
11. `gin.New()` + own middleware (slog logger, recovery, request ID) via `pkg/httpx`, never `gin.Default()`; mode from `GIN_MODE`.

## Deviations from the PRD (and why)

- **Shared HTTP/DB plumbing** lives in `pkg/httpx` (middleware, error body, graceful shutdown), `pkg/db` (embedded golang-migrate + GORM + `MarkProcessed`) and `pkg/jwtx`, instead of a copy of `internal/middleware` per service. Gateway-only middleware stays in `gateway/internal/middleware`.
- **Retry queues are per tier**: `<queue>.retry.1|2|3`, each with its own `x-message-ttl`, dead-lettering back to `<queue>`. A single `<queue>.retry` with per-message TTL blocks short delays behind long ones (head-of-line).
- **Orders start at `RESERVED`**: stock is locked in Redis before the insert, so there is no separate PENDING step. The frontend still renders PENDING.
- **`event.stock` queue** binds `order.created` (take seats) as well as `order.expired`/`order.cancelled` (release). The catalog had no consumer that lowers `events.remaining`.
- **Identity between services**: the gateway verifies the JWT, strips client-sent `X-User-*` headers and sets `X-User-ID/Role/Email`. Only the gateway port is meant to be public.
- **SSE**: the gateway's exclusive `gateway.sse.<id>` queue binds `order.*`; on each event (and every 15 s heartbeat) it refetches the order from the order service and sends the full order JSON.
- **Migrations run on service start** (embedded). `make migrate` restarts the services. Dev seed data: `auth` and `event` migration `000002_seed_dev`.
- **Payment** stores `simulate_fail` so a payment interrupted by a restart finishes the same way on startup; it publishes without an outbox (order service ignores a duplicate result because the order is no longer RESERVED).
- **Analytics** keeps a per-order projection (`order_facts`, latest status wins, terminal never overwritten) and aggregates with GROUP BY at read time, so out-of-order delivery cannot skew totals. It also counts `notification.sent` (published by notification, best effort).
- **Redis counts SOLD seats** (`sold:<event>`), and the Lua script compares against the quota passed in. An organizer changing the quota therefore needs no Redis update. The order service caches events for 5 s, so price/quota edits and deletes reach new orders within that window. The counter is seeded from a fresh `GET /events/{id}` (quota - remaining). Order's DB pool is `DB_MAX_CONNS` (60 in compose); postgres `max_connections=250`.
- **Event edit/delete** (`PUT`/`DELETE /api/events/{id}`, owner only): quota may shrink only down to the seats already taken (DB CHECK); delete only while nothing is sold. Both checks use the async `remaining` mirror, so an order reserved milliseconds earlier can slip past (documented `shortcut:` in the event repository).
- **Auth**: the refresh token is an httpOnly, Secure, SameSite=Strict cookie scoped to `/api/auth`, never in a JSON body or localStorage; the frontend keeps the access token in memory only. Refresh tokens are stored (`auth.refresh_tokens`) and rotated; replaying a revoked one revokes all of that user's sessions, except within `REFRESH_REUSE_GRACE` (30 s) of a rotation (two tabs refreshing at once). `POST /api/auth/logout` revokes.
- **Ops hardening**: `/metrics` is served on an internal port `:9091` (not published); `JWT_SECRET` (≥ 32 chars) and `GRAFANA_ADMIN_PASSWORD` are required; Grafana anonymous users are Viewers; infra ports bind to 127.0.0.1. HTTPS is left to the deploy (Phase 8).
- **CI** (`.github/workflows/ci.yml`): vet, unit + integration tests (testcontainers on the runner), domain coverage, backend image build, frontend lint + typecheck + build.
- **Not built**: Phase 8 bonus (Kafka/NATS transport, VPS deploy with Caddy).

## Load test results (k6, this laptop: 20 cores, Docker VM 8 GB, k6 inside the same VM)

- Correctness, every run: exactly 500 of 2,000 orders accepted, 1,500 `STOCK_NOT_ENOUGH`, 0 unexpected, `remaining=0`, analytics counts 500. 0 oversell.
- Server-side p95 `POST /orders` (Prometheus histograms): gateway ~45 ms, order service ~25 ms (accepted orders ~150 ms).
- Client-side p95 from k6: 191-342 ms on warm runs, up to 1.1 s right after a restart (cold pools). The gap is connection setup
  and scheduling with 2,000 VUs sharing the VM with 14 containers (k6 p95 connect ~400 ms). Run k6 from another machine
  for a clean client-side number.
