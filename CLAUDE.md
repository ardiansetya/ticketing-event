# TiketKu

Ticketing app built to learn RabbitMQ. Spec: `docs/PRD.md` (source of truth; update it before changing event names or payloads).

- `fe/`: Next.js 15, talks only to the gateway (`NEXT_PUBLIC_API_URL`, default `http://localhost:8080/api`).
- `be/`: Go workspace (`go.work`): `pkg` (shared) + `gateway auth event order payment notification`.
- `deploy/docker-compose.yml`: postgres 17, redis 7, rabbitmq 4, mailpit, and the Go services (one image, `be/Dockerfile`).

## Commands

`make up | down | reset | test | lint | migrate | smoke | replay-dlq QUEUE=<queue>`. Without `make`, run the
compose and go commands from the Makefile directly. Frontend: `cd fe && pnpm dev`.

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
- **Not built yet**: analytics service (`/api/organizer/stats/*` returns 501), Prometheus `/metrics` + Grafana, k6 load test (Phase 7), testcontainers integration tests and the 70% coverage target.
