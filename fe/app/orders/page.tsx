"use client"

import { ArrowRight } from "@phosphor-icons/react"
import { useQueries, useQuery } from "@tanstack/react-query"
import { motion } from "motion/react"
import Image from "next/image"
import Link from "next/link"
import { Button, buttonVariants } from "@/components/ui/button"
import { api } from "@/lib/api"
import { eventImage, rupiah, shortDate, STATUS_LABEL } from "@/lib/format"
import { useRequireRole } from "@/lib/use-require-role"
import type { OrderStatus } from "@/lib/types"
import { cn } from "@/lib/utils"

const TONE: Record<OrderStatus, string> = {
  PENDING: "border border-border text-muted-foreground",
  RESERVED: "bg-primary text-primary-foreground",
  PAID: "bg-foreground text-background",
  EXPIRED: "bg-destructive/10 text-destructive",
  FAILED: "bg-destructive/10 text-destructive",
}

export default function OrdersPage() {
  const session = useRequireRole("buyer")
  const orders = useQuery({ queryKey: ["orders"], queryFn: api.orders, enabled: !!session })
  const eventIds = [...new Set(orders.data?.map((o) => o.event_id))]
  const events = useQueries({
    queries: eventIds.map((id) => ({ queryKey: ["event", id], queryFn: () => api.event(id) })),
  })
  const eventById = new Map(events.flatMap((e) => (e.data ? [[e.data.id, e.data] as const] : [])))

  return (
    <div className="mx-auto max-w-[1100px] px-4 py-10 md:px-8 md:py-16">
      <h1 className="text-4xl font-semibold tracking-tighter md:text-6xl">Pesanan saya</h1>

      {(!session || orders.isPending) && (
        <div aria-hidden className="mt-10 grid animate-pulse gap-4">
          {[0, 1, 2].map((i) => (
            <div key={i} className="h-28 rounded-xl bg-muted" />
          ))}
        </div>
      )}

      {orders.isError && (
        <div className="mt-10 rounded-xl border border-border p-8">
          <p className="font-medium">Riwayat pesanan gagal dimuat.</p>
          <Button variant="outline" className="mt-4" onClick={() => orders.refetch()}>
            Coba lagi
          </Button>
        </div>
      )}

      {orders.data?.length === 0 && (
        <div className="mt-10 rounded-xl bg-muted p-10">
          <p className="text-lg font-medium">Kamu belum punya pesanan.</p>
          <p className="mt-1 text-muted-foreground">Pilih event dan pesan sampai 4 tiket sekaligus.</p>
          <Link href="/#events" className={buttonVariants({ className: "mt-5" })}>
            Lihat event
          </Link>
        </div>
      )}

      {!!orders.data?.length && (
        <ul className="mt-10 grid gap-4">
          {orders.data.map((o, i) => {
            const ev = eventById.get(o.event_id)
            return (
              <motion.li
                key={o.id}
                initial={{ opacity: 0, y: 16 }}
                animate={{ opacity: 1, y: 0 }}
                transition={{ duration: 0.5, delay: Math.min(i, 8) * 0.05, ease: [0.16, 1, 0.3, 1] }}
              >
                <Link
                  href={`/checkout/${o.id}`}
                  className="group grid grid-cols-[72px_1fr] items-center gap-4 rounded-xl border border-border p-3 transition-colors hover:bg-muted/60 sm:grid-cols-[96px_1fr_auto] sm:gap-6 sm:p-4"
                >
                  <div className="relative aspect-square overflow-hidden rounded-lg bg-muted">
                    <Image src={eventImage(o.event_id, 300, 300)} alt="" fill sizes="96px" className="object-cover" />
                  </div>
                  <div className="min-w-0">
                    <p className="truncate font-medium">{ev?.name ?? "Memuat event..."}</p>
                    <p className="mt-1 text-sm text-muted-foreground">
                      {o.qty} tiket, <span className="font-mono tabular-nums">{rupiah(o.amount)}</span>
                      {ev && <>, {shortDate(ev.starts_at)}</>}
                    </p>
                    <span className={cn("mt-2 inline-flex h-7 items-center rounded-full px-3 text-xs font-medium sm:hidden", TONE[o.status])}>
                      {STATUS_LABEL[o.status]}
                    </span>
                  </div>
                  <div className="hidden items-center gap-3 sm:flex">
                    <span className={cn("inline-flex h-8 items-center rounded-full px-3.5 text-sm font-medium", TONE[o.status])}>
                      {STATUS_LABEL[o.status]}
                    </span>
                    <ArrowRight className="size-5 text-muted-foreground transition-transform group-hover:translate-x-1" aria-hidden />
                  </div>
                </Link>
              </motion.li>
            )
          })}
        </ul>
      )}
    </div>
  )
}
