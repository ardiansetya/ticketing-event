import { z } from "zod"
import { getAccessToken, setSession } from "./session"
import {
  ApiErrorBody,
  CreatedOrder,
  Event,
  EventPage,
  EventStats,
  Order,
  Payment,
  Session,
  type NewEvent,
  type Role,
} from "./types"

export const API_URL = process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080/api"

export class ApiError extends Error {
  constructor(public status: number, public code: string, message: string) {
    super(message)
  }
}

type Init = RequestInit & { auth?: boolean }

async function send(path: string, init: Init): Promise<Response> {
  const headers = new Headers(init.headers)
  if (init.body) headers.set("Content-Type", "application/json")
  const token = init.auth ? getAccessToken() : null
  if (token) headers.set("Authorization", `Bearer ${token}`)
  // credentials: the httpOnly refresh cookie must ride along on /auth/* calls to the gateway origin.
  return fetch(`${API_URL}${path}`, { ...init, headers, credentials: "include" })
}

let refreshing: Promise<boolean> | null = null

/** One refresh in flight at a time; concurrent 401s wait for the same result. */
function refresh(): Promise<boolean> {
  refreshing ??= (async () => {
    const res = await send("/auth/refresh", { method: "POST" }).catch(() => null)
    if (!res?.ok) {
      setSession(null)
      return false
    }
    setSession(Session.parse(await res.json()))
    return true
  })().finally(() => {
    refreshing = null
  })
  return refreshing
}

export async function authedFetch(path: string, init: Init = {}): Promise<Response> {
  let res = await send(path, { ...init, auth: true })
  if (res.status === 401 && (await refresh())) res = await send(path, { ...init, auth: true })
  return res
}

async function request<S extends z.ZodType>(schema: S, path: string, init: Init = {}): Promise<z.infer<S>> {
  const res = init.auth ? await authedFetch(path, init) : await send(path, init)
  const body: unknown = await res.json().catch(() => null)
  if (!res.ok) {
    const err = ApiErrorBody.safeParse(body)
    throw err.success
      ? new ApiError(res.status, err.data.error.code, err.data.error.message)
      : new ApiError(res.status, "UNKNOWN", "Terjadi kesalahan. Coba lagi.")
  }
  return schema.parse(body)
}

const json = (data: unknown) => JSON.stringify(data)

export const api = {
  register: (email: string, password: string, role: Role) =>
    request(Session, "/auth/register", { method: "POST", body: json({ email, password, role }) }),
  login: (email: string, password: string) =>
    request(Session, "/auth/login", { method: "POST", body: json({ email, password }) }),
  logout: () => request(z.null(), "/auth/logout", { method: "POST" }),

  events: (page: number, limit: number) => request(EventPage, `/events?page=${page}&limit=${limit}`),
  event: (id: string) => request(Event, `/events/${id}`),
  createEvent: (input: NewEvent) =>
    request(Event, "/events", {
      method: "POST",
      auth: true,
      body: json({ ...input, starts_at: new Date(input.starts_at).toISOString() }),
    }),

  updateEvent: (id: string, input: NewEvent) =>
    request(Event, `/events/${id}`, {
      method: "PUT",
      auth: true,
      body: json({ ...input, starts_at: new Date(input.starts_at).toISOString() }),
    }),
  deleteEvent: (id: string) => request(z.null(), `/events/${id}`, { method: "DELETE", auth: true }),

  createOrder: (eventId: string, qty: number, idempotencyKey: string) =>
    request(CreatedOrder, "/orders", {
      method: "POST",
      auth: true,
      headers: { "Idempotency-Key": idempotencyKey },
      body: json({ event_id: eventId, qty }),
    }),
  orders: () => request(Order.array(), "/orders", { auth: true }),
  order: (id: string) => request(Order, `/orders/${id}`, { auth: true }),

  pay: (orderId: string, fail: boolean) =>
    request(Payment, `/payments${fail ? "?fail=true" : ""}`, {
      method: "POST",
      auth: true,
      body: json({ order_id: orderId }),
    }),

  stats: (eventId: string) => request(EventStats, `/organizer/stats/${eventId}`, { auth: true }),
}
