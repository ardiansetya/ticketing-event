import { z } from "zod"

// Mirrors the PRD data model. Every gateway response is parsed through these at the boundary.

export const ORDER_STATUSES = ["PENDING", "RESERVED", "PAID", "EXPIRED", "FAILED"] as const
export const OrderStatus = z.enum(ORDER_STATUSES)
export type OrderStatus = z.infer<typeof OrderStatus>
export const TERMINAL_STATUSES: readonly OrderStatus[] = ["PAID", "EXPIRED", "FAILED"]

export const Role = z.enum(["buyer", "organizer"])
export type Role = z.infer<typeof Role>

export const User = z.object({ id: z.string(), email: z.string(), role: Role })
export type User = z.infer<typeof User>

// The refresh token never reaches JS: the gateway sets it as an httpOnly cookie.
export const Session = z.object({ access_token: z.string(), user: User })
export type Session = z.infer<typeof Session>

export const Event = z.object({
  id: z.string(),
  organizer_id: z.string(),
  name: z.string(),
  venue: z.string(),
  starts_at: z.string(),
  price: z.number().int(),
  quota: z.number().int(),
  remaining: z.number().int(),
  created_at: z.string(),
})
export type Event = z.infer<typeof Event>

export const EventPage = z.object({
  items: z.array(Event),
  page: z.number().int(),
  limit: z.number().int(),
  total: z.number().int(),
})
export type EventPage = z.infer<typeof EventPage>

export const Order = z.object({
  id: z.string(),
  user_id: z.string(),
  event_id: z.string(),
  qty: z.number().int(),
  amount: z.number().int(),
  status: OrderStatus,
  expires_at: z.string(),
  created_at: z.string(),
  updated_at: z.string(),
})
export type Order = z.infer<typeof Order>

export const CreatedOrder = z.object({ order_id: z.string() })

export const Payment = z.object({
  id: z.string(),
  order_id: z.string(),
  amount: z.number().int(),
  status: z.string(),
  created_at: z.string(),
})

export const EventStats = z.object({
  event_id: z.string(),
  sold: z.number().int(),
  revenue: z.number().int(),
  orders: z.record(OrderStatus, z.number().int()),
})
export type EventStats = z.infer<typeof EventStats>

export const ApiErrorBody = z.object({ error: z.object({ code: z.string(), message: z.string() }) })

// Form inputs (client-side validation; the gateway validates again).
export const Credentials = z.object({
  email: z.email("Email tidak valid"),
  password: z.string().min(8, "Minimal 8 karakter"),
})
export const Registration = Credentials.extend({ role: Role })

export const NewEvent = z.object({
  name: z.string().trim().min(3, "Minimal 3 karakter"),
  venue: z.string().trim().min(3, "Minimal 3 karakter"),
  starts_at: z.string().min(1, "Wajib diisi").refine((v) => new Date(v) > new Date(), "Tanggal harus di masa depan"),
  price: z.coerce.number().int("Harus bilangan bulat").min(0, "Tidak boleh negatif"),
  quota: z.coerce.number().int("Harus bilangan bulat").min(1, "Minimal 1"),
})
export type NewEvent = z.infer<typeof NewEvent>

export const MAX_TICKETS_PER_ORDER = 4
