# TiketKu frontend

Next.js 15 (App Router, TypeScript strict), Tailwind v4, shadcn/ui, TanStack Query, Zod, Motion, Lenis.

```bash
pnpm install
cp .env.example .env.local
pnpm dev
```

Mock accounts: `pembeli@tiketku.test` and `organizer@tiketku.test`, password `password123`.

## Pages

| Route | Who | What |
|---|---|---|
| `/` | all | hero + upcoming events with remaining quota, paginated |
| `/events/[id]` | all | detail, order 1-4 tickets (sends `Idempotency-Key`) |
| `/checkout/[orderId]` | buyer | live status over SSE, 10-minute countdown, pay success / simulate failure |
| `/orders` | buyer | order history |
| `/login`, `/register` | all | email + password, role picked at register |
| `/organizer/dashboard` | organizer | create event, sales per event (polls stats every 5s) |

## Mock gateway

`app/api/[...path]` + `mock/gateway.ts` implement the PRD REST contract in memory so the UI runs before `be/` exists.
When `be/gateway` is up, delete both and set `NEXT_PUBLIC_API_URL` to the gateway (or add a rewrite).

Contract details the Go gateway must match (the PRD leaves these open):

- `POST /auth/login|register|refresh` return `{ access_token, refresh_token, user: { id, email, role } }`.
- `GET /events` returns `{ items, page, limit, total }`.
- `GET /stream/orders/{id}` reads the JWT from the `Authorization` header; each SSE `data:` is the full order JSON.
- `GET /organizer/stats/{eventId}` returns `{ event_id, sold, revenue, orders: { PENDING, RESERVED, PAID, EXPIRED, FAILED } }`.
- Errors use `{ "error": { "code", "message" } }`.

`node scripts/smoke.mjs http://localhost:3000` checks that contract end to end (idempotency, SSE to PAID, fail and expiry return stock). Run the server with `MOCK_ORDER_TTL_SECONDS=20` so the expiry case finishes.
