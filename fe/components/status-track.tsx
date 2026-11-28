"use client"

import { CheckCircle, Clock, Hourglass, LockSimple, XCircle } from "@phosphor-icons/react"
import { motion } from "motion/react"
import { STATUS_LABEL } from "@/lib/format"
import type { OrderStatus } from "@/lib/types"
import { cn } from "@/lib/utils"

const HAPPY: OrderStatus[] = ["PENDING", "RESERVED", "PAID"]
const ICON = { PENDING: LockSimple, RESERVED: Clock, PAID: CheckCircle, EXPIRED: Hourglass, FAILED: XCircle }

/** The order's path through the state machine. A bad ending replaces the last step. */
export function StatusTrack({ status, layoutId = "status-pill" }: { status: OrderStatus; layoutId?: string }) {
  const steps: OrderStatus[] = status === "EXPIRED" || status === "FAILED" ? ["PENDING", "RESERVED", status] : HAPPY
  const current = steps.indexOf(status)

  return (
    <ol className="grid gap-2 sm:grid-cols-3" aria-label="Status pesanan">
      {steps.map((s, i) => {
        const Icon = ICON[s]
        const active = i === current
        const done = i < current
        const bad = active && (s === "EXPIRED" || s === "FAILED")
        return (
          <li key={s} aria-current={active ? "step" : undefined} className="relative">
            {active && (
              <motion.span
                layoutId={layoutId}
                className={cn("absolute inset-0 rounded-full", bad ? "bg-destructive/15" : "bg-primary")}
                transition={{ type: "spring", stiffness: 260, damping: 30 }}
              />
            )}
            <span
              className={cn(
                "relative flex h-11 items-center justify-center gap-2 rounded-full px-3 text-sm font-medium transition-colors",
                active && !bad && "text-primary-foreground",
                bad && "text-destructive",
                !active && (done ? "text-foreground" : "text-muted-foreground"),
                !active && "border border-border"
              )}
            >
              <Icon weight={active || done ? "fill" : "regular"} className="size-4" aria-hidden />
              <span className="truncate">{STATUS_LABEL[s]}</span>
            </span>
          </li>
        )
      })}
    </ol>
  )
}
