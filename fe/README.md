# TiketKu frontend

Next.js 15 (App Router, TypeScript strict), Tailwind v4, shadcn/ui, TanStack Query, Zod, Motion, Lenis.

```bash
make up            # from the repo root: backend + infra (see ../CLAUDE.md)
pnpm install
cp .env.example .env.local
pnpm dev           # http://localhost:3000 (must match the gateway's CORS_ORIGIN)
```

Dev accounts (seeded by the backend): `pembeli@tiketku.test` and `organizer@tiketku.test`, password `password123`.

## Pages

| Route | Who | What |
|---|---|---|
| `/` | all | hero + upcoming events with remaining quota, paginated |
| `/events/[id]` | all | detail, order 1-4 tickets (sends `Idempotency-Key`) |
| `/checkout/[orderId]` | buyer | live status over SSE, payment countdown, pay success / simulate failure |
| `/orders` | buyer | order history |
| `/login`, `/register` | all | email + password, role picked at register |
| `/organizer/dashboard` | organizer | create event, sales per event (stats need the analytics service, P1) |

## Gateway contract

The PRD leaves these shapes open; `be/gateway` implements them:

- `POST /auth/login|register|refresh` return `{ access_token, refresh_token, user: { id, email, role } }`.
- `GET /events` returns `{ items, page, limit, total }`.
- `GET /stream/orders/{id}` reads the JWT from the `Authorization` header; each SSE `data:` is the full order JSON.
- `GET /organizer/stats/{eventId}` returns `{ event_id, sold, revenue, orders: { PENDING, RESERVED, PAID, EXPIRED, FAILED } }` (501 until analytics exists).
- Errors use `{ "error": { "code", "message" } }`.

`make smoke` (or `node scripts/smoke.mjs http://localhost:8080`) checks that contract end to end: idempotency, SSE to PAID,
payment failure and expiry returning stock. Start the backend with `ORDER_TTL=30s` so the expiry case finishes.
