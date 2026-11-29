// War tiket (PRD Phase 7): 2,000 buyers race for an event with 500 seats.
// Pass = exactly 500 orders accepted, 0 oversell, p95 POST /orders < 200 ms.
//
//   make loadtest   (runs grafana/k6 inside the compose network)
import http from "k6/http";
import { Counter } from "k6/metrics";
import { sleep } from "k6";

const BASE = __ENV.BASE_URL || "http://localhost:8080/api";
const BUYERS = Number(__ENV.BUYERS || 2000);
const QUOTA = Number(__ENV.QUOTA || 500);
const JSON_HEADERS = { "Content-Type": "application/json" };

const accepted = new Counter("orders_accepted");
const soldOut = new Counter("orders_sold_out");
const unexpected = new Counter("orders_unexpected");

export const options = {
  setupTimeout: "5m",
  scenarios: {
    war: { executor: "per-vu-iterations", vus: BUYERS, iterations: 1, maxDuration: "2m" },
  },
  thresholds: {
    "http_req_duration{name:create_order}": ["p(95)<200"],
    orders_accepted: [`count==${QUOTA}`],
    orders_unexpected: ["count==0"],
    // Always-true thresholds: they only make k6 print the per-phase breakdown for create_order.
    "http_req_waiting{name:create_order}": ["p(95)>=0"],
    "http_req_connecting{name:create_order}": ["p(95)>=0"],
    "http_req_blocked{name:create_order}": ["p(95)>=0"],
  },
  summaryTrendStats: ["avg", "med", "p(90)", "p(95)", "p(99)", "max"],
};

function post(path, body, token, extra = {}) {
  const headers = { ...JSON_HEADERS, ...(token ? { Authorization: `Bearer ${token}` } : {}), ...extra.headers };
  return http.post(`${BASE}${path}`, JSON.stringify(body), { headers, tags: extra.tags });
}

export function setup() {
  const org = post("/auth/login", { email: "organizer@tiketku.test", password: "password123" }).json();
  const event = post(
    "/events",
    {
      name: `War tiket ${new Date().toISOString()}`,
      venue: "Load test arena",
      starts_at: new Date(Date.now() + 30 * 864e5).toISOString(),
      price: 100000,
      quota: QUOTA,
    },
    org.access_token,
  ).json();

  // One buyer per VU: the gateway rate limit is per user, and a real war has many users.
  const run = Date.now();
  const tokens = [];
  for (let i = 0; i < BUYERS; i += 100) {
    const batch = [];
    for (let j = i; j < Math.min(i + 100, BUYERS); j++) {
      batch.push(["POST", `${BASE}/auth/register`,
        JSON.stringify({ email: `k6-${run}-${j}@load.test`, password: "password123", role: "buyer" }),
        { headers: JSON_HEADERS, tags: { name: "register" } }]);
    }
    for (const res of http.batch(batch)) tokens.push(res.json("access_token"));
  }
  return { eventId: event.id, tokens, orgToken: org.access_token };
}

export default function (data) {
  const res = post("/orders", { event_id: data.eventId, qty: 1 }, data.tokens[__VU - 1], {
    headers: { "Idempotency-Key": `${data.eventId}-${__VU}` },
    tags: { name: "create_order" },
  });
  if (res.status === 202) accepted.add(1);
  else if (res.status === 409 && res.json("error.code") === "STOCK_NOT_ENOUGH") soldOut.add(1);
  else {
    unexpected.add(1);
    console.warn(`unexpected ${res.status}: ${res.body}`);
  }
}

// Cross-check the system of record: the quota mirror reaches exactly 0 and analytics counts exactly QUOTA orders.
export function teardown(data) {
  const auth = { headers: { Authorization: `Bearer ${data.orgToken}` } };
  let remaining, reserved;
  for (let i = 0; i < 60; i++) {
    remaining = http.get(`${BASE}/events/${data.eventId}`).json("remaining");
    reserved = http.get(`${BASE}/organizer/stats/${data.eventId}`, auth).json("orders.RESERVED");
    if (remaining === 0 && reserved === QUOTA) break;
    sleep(0.5);
  }
  console.log(`event remaining=${remaining}, orders in analytics=${reserved}, quota=${QUOTA}`);
  if (remaining !== 0 || reserved !== QUOTA) {
    throw new Error(`OVERSELL CHECK FAILED: remaining=${remaining} orders=${reserved} quota=${QUOTA}`);
  }
}
