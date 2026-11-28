/**
 * In-memory stand-in for the Go gateway so the frontend runs before the backend exists.
 * Implements the PRD REST contract under /api. Delete app/api + this folder once be/gateway is up,
 * then point NEXT_PUBLIC_API_URL (or a next.config rewrite) at it.
 */
import { randomUUID } from "node:crypto"
import type { Event, Order, OrderStatus, Role, User } from "@/lib/types"
import { MAX_TICKETS_PER_ORDER, NewEvent, Registration, TERMINAL_STATUSES } from "@/lib/types"

const ORDER_TTL_MS = Number(process.env.MOCK_ORDER_TTL_SECONDS ?? 600) * 1000
const ACCESS_TTL_MS = 15 * 60 * 1000
const REFRESH_TTL_MS = 7 * 24 * 60 * 60 * 1000

type Token = { userId: string; kind: "access" | "refresh"; exp: number }
type Db = {
  // shortcut: mock stores plain passwords in memory; the real auth service uses bcrypt.
  users: Map<string, User & { password: string }>
  tokens: Map<string, Token>
  events: Map<string, Event>
  orders: Map<string, Order>
  idempotency: Map<string, string>
  payments: Map<string, { id: string; order_id: string; amount: number; status: string; created_at: string }>
  listeners: Map<string, Set<(o: Order) => void>>
}

const g = globalThis as unknown as { __tiketkuDb?: Db }
const db: Db = (g.__tiketkuDb ??= seed())

function seed(): Db {
  const d: Db = {
    users: new Map(),
    tokens: new Map(),
    events: new Map(),
    orders: new Map(),
    idempotency: new Map(),
    payments: new Map(),
    listeners: new Map(),
  }
  const organizer = { id: randomUUID(), email: "organizer@tiketku.test", password: "password123", role: "organizer" as Role }
  const buyer = { id: randomUUID(), email: "pembeli@tiketku.test", password: "password123", role: "buyer" as Role }
  d.users.set(organizer.email, organizer)
  d.users.set(buyer.email, buyer)

  const day = 24 * 60 * 60 * 1000
  const rows: [string, string, number, number, number, number][] = [
    ["Senandung Senja: Tur Akhir Tahun", "Istora Senayan, Jakarta", 18, 450_000, 500, 37],
    ["Arsitektur Event-Driven dengan Go", "Sabuga ITB, Bandung", 9, 150_000, 200, 112],
    ["Festival Jazz Kota Tua", "Taman Fatahillah, Jakarta", 33, 325_000, 800, 641],
    ["Workshop RabbitMQ untuk Pemula", "Graha Sabha Pramana, Yogyakarta", 5, 75_000, 60, 0],
    ["Malam Akustik Braga", "Gedung Merdeka, Bandung", 24, 120_000, 150, 9],
    ["Tur Stand-up Nusantara", "Dyandra Convention Center, Surabaya", 47, 200_000, 1200, 1093],
  ]
  for (const [name, venue, inDays, price, quota, remaining] of rows) {
    const id = randomUUID()
    const startsAt = new Date(Date.now() + inDays * day)
    startsAt.setUTCHours(12, 0, 0, 0) // 19:00 WIB
    d.events.set(id, {
      id,
      organizer_id: organizer.id,
      name,
      venue,
      starts_at: startsAt.toISOString(),
      price,
      quota,
      remaining,
      created_at: new Date().toISOString(),
    })
  }
  return d
}

// ---------- helpers ----------

const now = () => new Date().toISOString()
const ok = (body: unknown, status = 200) => Response.json(body, { status })
const fail = (status: number, code: string, message: string) => Response.json({ error: { code, message } }, { status })

function issue(user: User) {
  const access = randomUUID()
  const refresh = randomUUID()
  db.tokens.set(access, { userId: user.id, kind: "access", exp: Date.now() + ACCESS_TTL_MS })
  db.tokens.set(refresh, { userId: user.id, kind: "refresh", exp: Date.now() + REFRESH_TTL_MS })
  return { access_token: access, refresh_token: refresh, user: { id: user.id, email: user.email, role: user.role } }
}

function userById(id: string) {
  for (const u of db.users.values()) if (u.id === id) return u
}

function authUser(req: Request, role?: Role): User | Response {
  const token = req.headers.get("authorization")?.replace(/^Bearer /, "")
  const t = token ? db.tokens.get(token) : undefined
  const user = t && t.kind === "access" && t.exp > Date.now() ? userById(t.userId) : undefined
  if (!user) return fail(401, "UNAUTHORIZED", "Sesi berakhir, silakan masuk lagi")
  if (role && user.role !== role) return fail(403, "FORBIDDEN", "Akses ditolak")
  return user
}

async function body(req: Request): Promise<Record<string, unknown>> {
  return (await req.json().catch(() => ({}))) as Record<string, unknown>
}

function setStatus(order: Order, status: OrderStatus) {
  order.status = status
  order.updated_at = now()
  if (status === "EXPIRED" || status === "FAILED") {
    const ev = db.events.get(order.event_id)
    if (ev) ev.remaining += order.qty // stock_release
  }
  db.listeners.get(order.id)?.forEach((l) => l(order))
}

// ---------- routes ----------

export async function handle(req: Request, path: string[]): Promise<Response> {
  const [head, id, extra] = path
  const m = req.method
  const url = new URL(req.url)

  if (head === "auth") {
    const b = await body(req)
    if (m === "POST" && id === "register") {
      const parsed = Registration.safeParse(b)
      if (!parsed.success) return fail(400, "VALIDATION_ERROR", parsed.error.issues[0].message)
      if (db.users.has(parsed.data.email)) return fail(409, "EMAIL_TAKEN", "Email sudah terdaftar")
      const user = { id: randomUUID(), ...parsed.data }
      db.users.set(user.email, user)
      return ok(issue(user), 201)
    }
    if (m === "POST" && id === "login") {
      const user = db.users.get(String(b.email ?? ""))
      if (!user || user.password !== b.password) return fail(401, "INVALID_CREDENTIALS", "Email atau password salah")
      return ok(issue(user))
    }
    if (m === "POST" && id === "refresh") {
      const t = db.tokens.get(String(b.refresh_token ?? ""))
      const user = t && t.kind === "refresh" && t.exp > Date.now() ? userById(t.userId) : undefined
      if (!user) return fail(401, "INVALID_REFRESH_TOKEN", "Sesi berakhir, silakan masuk lagi")
      db.tokens.delete(String(b.refresh_token)) // rotate
      return ok(issue(user))
    }
  }

  if (head === "events") {
    if (m === "GET" && !id) {
      const page = Math.max(1, Number(url.searchParams.get("page") ?? 1) || 1)
      const limit = Math.min(50, Math.max(1, Number(url.searchParams.get("limit") ?? 12) || 12))
      const all = [...db.events.values()].sort((a, b) => a.starts_at.localeCompare(b.starts_at))
      return ok({ items: all.slice((page - 1) * limit, page * limit), page, limit, total: all.length })
    }
    if (m === "GET" && id) {
      const ev = db.events.get(id)
      return ev ? ok(ev) : fail(404, "EVENT_NOT_FOUND", "Event tidak ditemukan")
    }
    if (m === "POST" && !id) {
      const user = authUser(req, "organizer")
      if (user instanceof Response) return user
      const parsed = NewEvent.safeParse(await body(req))
      if (!parsed.success) return fail(400, "VALIDATION_ERROR", parsed.error.issues[0].message)
      const ev: Event = { id: randomUUID(), organizer_id: user.id, ...parsed.data, remaining: parsed.data.quota, created_at: now() }
      db.events.set(ev.id, ev)
      return ok(ev, 201)
    }
  }

  if (head === "orders") {
    const user = authUser(req, "buyer")
    if (user instanceof Response) return user
    if (m === "POST" && !id) {
      const key = req.headers.get("idempotency-key")
      if (!key) return fail(400, "IDEMPOTENCY_KEY_REQUIRED", "Header Idempotency-Key wajib diisi")
      const existing = db.idempotency.get(`${user.id}:${key}`)
      if (existing) return ok({ order_id: existing }, 202)

      const b = await body(req)
      const qty = Number(b.qty)
      const ev = db.events.get(String(b.event_id ?? ""))
      if (!ev) return fail(404, "EVENT_NOT_FOUND", "Event tidak ditemukan")
      if (!Number.isInteger(qty) || qty < 1 || qty > MAX_TICKETS_PER_ORDER)
        return fail(400, "VALIDATION_ERROR", `Jumlah tiket 1 sampai ${MAX_TICKETS_PER_ORDER}`)
      if (ev.remaining < qty) return fail(409, "STOCK_NOT_ENOUGH", "Sisa kuota tidak cukup")

      ev.remaining -= qty // single-threaded JS: this is the "atomic DECRBY"
      const order: Order = {
        id: randomUUID(),
        user_id: user.id,
        event_id: ev.id,
        qty,
        amount: qty * ev.price,
        status: "PENDING",
        expires_at: new Date(Date.now() + ORDER_TTL_MS).toISOString(),
        created_at: now(),
        updated_at: now(),
      }
      db.orders.set(order.id, order)
      db.idempotency.set(`${user.id}:${key}`, order.id)
      setTimeout(() => order.status === "PENDING" && setStatus(order, "RESERVED"), 900)
      setTimeout(() => !TERMINAL_STATUSES.includes(order.status) && setStatus(order, "EXPIRED"), ORDER_TTL_MS)
      return ok({ order_id: order.id }, 202)
    }
    if (m === "GET" && !id) {
      const mine = [...db.orders.values()].filter((o) => o.user_id === user.id)
      return ok(mine.sort((a, b) => b.created_at.localeCompare(a.created_at)))
    }
    if (m === "GET" && id) {
      const o = db.orders.get(id)
      return o && o.user_id === user.id ? ok(o) : fail(404, "ORDER_NOT_FOUND", "Pesanan tidak ditemukan")
    }
  }

  if (head === "payments" && m === "POST") {
    const user = authUser(req, "buyer")
    if (user instanceof Response) return user
    const orderId = String((await body(req)).order_id ?? "")
    const order = db.orders.get(orderId)
    if (!order || order.user_id !== user.id) return fail(404, "ORDER_NOT_FOUND", "Pesanan tidak ditemukan")
    const prev = db.payments.get(order.id)
    if (prev) return ok(prev, 202) // idempotent per order_id
    if (order.status !== "RESERVED") return fail(409, "ORDER_NOT_PAYABLE", "Pesanan ini tidak bisa dibayar")

    const payment = { id: randomUUID(), order_id: order.id, amount: order.amount, status: "PROCESSING", created_at: now() }
    db.payments.set(order.id, payment)
    const willFail = url.searchParams.get("fail") === "true"
    setTimeout(() => {
      payment.status = willFail ? "FAILED" : "SUCCEEDED"
      if (order.status === "RESERVED") setStatus(order, willFail ? "FAILED" : "PAID")
    }, 1000 + Math.random() * 2000)
    return ok(payment, 202)
  }

  if (head === "stream" && id === "orders" && extra && m === "GET") {
    const user = authUser(req, "buyer")
    if (user instanceof Response) return user
    const order = db.orders.get(extra)
    if (!order || order.user_id !== user.id) return fail(404, "ORDER_NOT_FOUND", "Pesanan tidak ditemukan")
    return sse(req, order)
  }

  if (head === "organizer" && id === "stats" && extra && m === "GET") {
    const user = authUser(req, "organizer")
    if (user instanceof Response) return user
    const ev = db.events.get(extra)
    if (!ev || ev.organizer_id !== user.id) return fail(404, "EVENT_NOT_FOUND", "Event tidak ditemukan")
    const orders = { PENDING: 0, RESERVED: 0, PAID: 0, EXPIRED: 0, FAILED: 0 }
    let sold = 0
    let revenue = 0
    for (const o of db.orders.values()) {
      if (o.event_id !== ev.id) continue
      orders[o.status]++
      if (o.status === "PAID") {
        sold += o.qty
        revenue += o.amount
      }
    }
    return ok({ event_id: ev.id, sold, revenue, orders })
  }

  return fail(404, "NOT_FOUND", "Endpoint tidak ditemukan")
}

function sse(req: Request, order: Order): Response {
  const enc = new TextEncoder()
  let cleanup = () => {}
  const stream = new ReadableStream<Uint8Array>({
    start(controller) {
      const send = (o: Order) => {
        controller.enqueue(enc.encode(`event: order\ndata: ${JSON.stringify(o)}\n\n`))
        if (TERMINAL_STATUSES.includes(o.status)) cleanup()
      }
      const heartbeat = setInterval(() => controller.enqueue(enc.encode(": ping\n\n")), 15_000)
      const set = db.listeners.get(order.id) ?? new Set()
      db.listeners.set(order.id, set)
      cleanup = () => {
        cleanup = () => {}
        clearInterval(heartbeat)
        set.delete(send)
        try {
          controller.close()
        } catch {}
      }
      set.add(send)
      req.signal.addEventListener("abort", () => cleanup())
      send(order) // current snapshot first
    },
    cancel() {
      cleanup()
    },
  })
  return new Response(stream, {
    headers: { "Content-Type": "text/event-stream", "Cache-Control": "no-cache, no-transform", Connection: "keep-alive" },
  })
}
