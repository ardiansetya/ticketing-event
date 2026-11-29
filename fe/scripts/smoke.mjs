// End-to-end check of the gateway contract the UI depends on: idempotency, SSE status flow, pay success/fail, stock release.
// Usage: node scripts/smoke.mjs [baseUrl]   (run against the mock with MOCK_ORDER_TTL_SECONDS=20 to also cover expiry)
import assert from "node:assert/strict"

const BASE = (process.argv[2] ?? "http://localhost:3000") + "/api"
const sleep = (ms) => new Promise((r) => setTimeout(r, ms))

async function call(path, { token, ...init } = {}) {
  const headers = { "Content-Type": "application/json", ...init.headers }
  if (token) headers.Authorization = `Bearer ${token}`
  const res = await fetch(BASE + path, { ...init, headers })
  return { status: res.status, body: await res.json().catch(() => null) }
}

async function statuses(orderId, token, until) {
  const res = await fetch(`${BASE}/stream/orders/${orderId}`, { headers: { Authorization: `Bearer ${token}` } })
  const seen = []
  let buf = ""
  for await (const chunk of res.body.pipeThrough(new TextDecoderStream())) {
    buf += chunk
    for (const m of buf.matchAll(/data: (.*)\n\n/g)) seen.push(JSON.parse(m[1]).status)
    buf = buf.slice(buf.lastIndexOf("\n\n") + 2)
    if (until.includes(seen.at(-1))) return [...new Set(seen)]
  }
  return [...new Set(seen)]
}

const login = await call("/auth/login", { method: "POST", body: JSON.stringify({ email: "pembeli@tiketku.test", password: "password123" }) })
assert.equal(login.status, 200)
const token = login.body.access_token

const { body: page } = await call("/events?page=1&limit=50")
const ev = page.items.find((e) => e.remaining >= 4)
const before = ev.remaining

async function order(qty, key = crypto.randomUUID()) {
  return call("/orders", { method: "POST", token, headers: { "Idempotency-Key": key }, body: JSON.stringify({ event_id: ev.id, qty }) })
}
// The listed quota is updated asynchronously (event service consumes order.*), so poll for it.
async function remainingIs(want) {
  let got
  for (let i = 0; i < 50; i++) {
    got = (await call(`/events/${ev.id}`)).body.remaining
    if (got === want) return
    await sleep(200)
  }
  assert.equal(got, want, "event remaining")
}

// idempotency: same key 3x -> one order, stock taken once
const key = crypto.randomUUID()
const [a, b, c] = [await order(2, key), await order(2, key), await order(2, key)]
assert.equal(a.status, 202)
assert.equal(new Set([a.body.order_id, b.body.order_id, c.body.order_id]).size, 1)
await remainingIs(before - 2)
assert.equal((await call("/orders", { method: "POST", token, body: "{}" })).body.error.code, "IDEMPOTENCY_KEY_REQUIRED")
assert.equal((await order(5)).status, 400)

// happy path over SSE (the mock starts at PENDING; the Go backend reserves synchronously)
const paidStream = statuses(a.body.order_id, token, ["PAID"])
await sleep(1200)
assert.equal((await call("/payments", { method: "POST", token, body: JSON.stringify({ order_id: a.body.order_id }) })).status, 202)
const seen = await paidStream
assert.ok(seen.includes("RESERVED") && seen.at(-1) === "PAID", `stream saw ${seen}`)
const paid = (await call(`/orders/${a.body.order_id}`, { token })).body
assert.equal(paid.status, "PAID")
await remainingIs(before - 2)

// payment failure releases stock
const f = await order(1)
await sleep(1200)
await call("/payments?fail=true", { method: "POST", token, body: JSON.stringify({ order_id: f.body.order_id }) })
assert.ok((await statuses(f.body.order_id, token, ["FAILED"])).includes("FAILED"))
await remainingIs(before - 2)

// expiry releases stock (needs a short TTL: ORDER_TTL=30s on the backend, MOCK_ORDER_TTL_SECONDS on the mock)
const x = await order(1)
const expired = await Promise.race([statuses(x.body.order_id, token, ["EXPIRED"]), sleep(45_000).then(() => ["timeout"])])
assert.ok(expired.includes("EXPIRED"), `expected EXPIRED, got ${expired}`)
await remainingIs(before - 2)

console.log("smoke ok: idempotency, SSE PAID, fail -> FAILED + stock back, expiry -> EXPIRED + stock back")
