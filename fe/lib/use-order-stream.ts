"use client"

import { useQueryClient } from "@tanstack/react-query"
import { useEffect } from "react"
import { authedFetch } from "./api"
import { Order, TERMINAL_STATUSES } from "./types"

const RECONNECT_MS = 2000

/**
 * Subscribes to GET /stream/orders/{id} and writes each order snapshot into the ["order", id] query.
 * Uses fetch instead of EventSource so the JWT goes in a header, not the URL.
 * Contract: each SSE `data:` line is the full Order JSON.
 */
export function useOrderStream(orderId: string, enabled: boolean) {
  const qc = useQueryClient()

  useEffect(() => {
    if (!enabled) return
    const ac = new AbortController()

    async function run() {
      while (!ac.signal.aborted) {
        try {
          const res = await authedFetch(`/stream/orders/${orderId}`, {
            signal: ac.signal,
            headers: { Accept: "text/event-stream" },
          })
          if (res.status >= 400 && res.status < 500) return
          if (!res.ok || !res.body) throw new Error(`stream failed: ${res.status}`)

          const reader = res.body.pipeThrough(new TextDecoderStream()).getReader()
          let buf = ""
          for (;;) {
            const { value, done } = await reader.read()
            if (done) break
            buf += value.replace(/\r/g, "")
            let end: number
            while ((end = buf.indexOf("\n\n")) >= 0) {
              const data = buf
                .slice(0, end)
                .split("\n")
                .filter((l) => l.startsWith("data:"))
                .map((l) => l.slice(5).trimStart())
                .join("\n")
              buf = buf.slice(end + 2)
              if (!data) continue
              const order = Order.parse(JSON.parse(data))
              qc.setQueryData(["order", orderId], order)
              if (TERMINAL_STATUSES.includes(order.status)) return
            }
          }
        } catch {
          if (ac.signal.aborted) return
        }
        await new Promise((r) => setTimeout(r, RECONNECT_MS))
        // a transition may have happened while disconnected
        await qc.invalidateQueries({ queryKey: ["order", orderId] })
      }
    }

    run()
    return () => ac.abort()
  }, [orderId, enabled, qc])
}
