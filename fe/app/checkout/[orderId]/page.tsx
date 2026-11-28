"use client"

import { CheckCircle, Hourglass, XCircle } from "@phosphor-icons/react"
import { useMutation, useQuery } from "@tanstack/react-query"
import { AnimatePresence, motion } from "motion/react"
import Link from "next/link"
import { useParams } from "next/navigation"
import { useEffect, useState } from "react"
import { FormError } from "@/components/field"
import { StatusTrack } from "@/components/status-track"
import { Button, buttonVariants } from "@/components/ui/button"
import { api } from "@/lib/api"
import { eventDate, rupiah, STATUS_LABEL } from "@/lib/format"
import { useOrderStream } from "@/lib/use-order-stream"
import { useRequireRole } from "@/lib/use-require-role"
import { TERMINAL_STATUSES, type Order } from "@/lib/types"

export default function CheckoutPage() {
  const { orderId } = useParams<{ orderId: string }>()
  const session = useRequireRole("buyer")
  const order = useQuery({ queryKey: ["order", orderId], queryFn: () => api.order(orderId), enabled: !!session })
  const eventId = order.data?.event_id
  const event = useQuery({ queryKey: ["event", eventId], queryFn: () => api.event(eventId!), enabled: !!eventId })
  const live = !!order.data && !TERMINAL_STATUSES.includes(order.data.status)
  useOrderStream(orderId, live)

  if (!session || order.isPending) return <CheckoutSkeleton />
  if (order.isError)
    return (
      <div className="mx-auto max-w-3xl px-4 py-24">
        <h1 className="text-3xl font-semibold tracking-tight">Pesanan tidak ditemukan.</h1>
        <Link href="/orders" className={buttonVariants({ variant: "outline", className: "mt-6" })}>
          Lihat pesanan saya
        </Link>
      </div>
    )

  const o = order.data
  return (
    <div className="mx-auto max-w-3xl px-4 py-10 md:py-16">
      <p className="font-mono text-sm text-muted-foreground">Pesanan {o.id.slice(0, 8)}</p>
      <h1 className="mt-2 text-3xl font-semibold tracking-tight text-balance md:text-5xl">
        {event.data?.name ?? <span className="inline-block h-10 w-2/3 animate-pulse rounded-lg bg-muted align-middle" />}
      </h1>
      {event.data && (
        <p className="mt-2 text-muted-foreground">
          {eventDate(event.data.starts_at)}, {event.data.venue}
        </p>
      )}

      <div className="mt-10">
        <StatusTrack status={o.status} />
        <p className="sr-only" aria-live="polite">
          Status: {STATUS_LABEL[o.status]}
        </p>
      </div>

      <dl className="mt-10 grid grid-cols-2 gap-6 rounded-xl border border-border p-6 md:p-8">
        <div>
          <dt className="text-sm text-muted-foreground">Jumlah tiket</dt>
          <dd className="mt-1 font-mono text-xl tabular-nums">{o.qty}</dd>
        </div>
        <div>
          <dt className="text-sm text-muted-foreground">Total bayar</dt>
          <dd className="mt-1 font-mono text-xl tabular-nums">{rupiah(o.amount)}</dd>
        </div>
      </dl>

      <AnimatePresence mode="wait">
        <motion.section
          key={o.status}
          initial={{ opacity: 0, y: 16 }}
          animate={{ opacity: 1, y: 0 }}
          exit={{ opacity: 0, y: -8 }}
          transition={{ duration: 0.4, ease: [0.16, 1, 0.3, 1] }}
          className="mt-8"
        >
          <StatusPanel order={o} />
        </motion.section>
      </AnimatePresence>
    </div>
  )
}

function StatusPanel({ order }: { order: Order }) {
  switch (order.status) {
    case "PENDING":
      return (
        <div className="rounded-xl bg-muted p-6 md:p-8">
          <p className="text-lg font-medium">Kursi sedang dikunci untukmu.</p>
          <p className="mt-1 text-muted-foreground">Biasanya hanya butuh beberapa detik.</p>
        </div>
      )
    case "RESERVED":
      return <PayPanel order={order} />
    case "PAID":
      return (
        <Outcome icon={<CheckCircle weight="fill" className="size-8 text-primary" aria-hidden />} title="Pembayaran berhasil.">
          E-ticket dengan QR code dikirim ke email kamu.
        </Outcome>
      )
    case "FAILED":
      return (
        <Outcome icon={<XCircle weight="fill" className="size-8 text-destructive" aria-hidden />} title="Pembayaran gagal." eventId={order.event_id}>
          Kursimu sudah dilepas kembali. Kamu bisa memesan ulang selama kuota masih ada.
        </Outcome>
      )
    case "EXPIRED":
      return (
        <Outcome icon={<Hourglass weight="fill" className="size-8 text-destructive" aria-hidden />} title="Waktu pembayaran habis." eventId={order.event_id}>
          Pesanan dibatalkan otomatis dan kursinya dikembalikan.
        </Outcome>
      )
  }
}

function PayPanel({ order }: { order: Order }) {
  const left = useCountdown(order.expires_at)
  const pay = useMutation({ mutationFn: (fail: boolean) => api.pay(order.id, fail) })
  const waiting = pay.isPending || pay.isSuccess
  const mm = String(Math.floor(left / 60)).padStart(2, "0")
  const ss = String(left % 60).padStart(2, "0")

  return (
    <div className="rounded-xl border border-border p-6 md:p-8">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <p className="text-sm text-muted-foreground">Sisa waktu pembayaran</p>
          <p
            className={`mt-1 font-mono text-5xl font-medium tabular-nums md:text-6xl ${left <= 60 ? "text-destructive" : ""}`}
            role="timer"
            aria-label={`${mm} menit ${ss} detik`}
          >
            {mm}:{ss}
          </p>
        </div>
        {left === 0 && <p className="text-sm text-muted-foreground">Menunggu konfirmasi dari server...</p>}
      </div>

      <div className="mt-8 grid gap-3 sm:grid-cols-[1fr_auto]">
        <Button size="lg" disabled={waiting || left === 0} onClick={() => pay.mutate(false)}>
          {waiting ? "Memproses pembayaran..." : `Bayar ${rupiah(order.amount)}`}
        </Button>
        <Button size="lg" variant="outline" disabled={waiting || left === 0} onClick={() => pay.mutate(true)}>
          Simulasikan gagal
        </Button>
      </div>
      <div className="mt-4">
        <FormError message={pay.error?.message} />
      </div>
      <p className="mt-4 text-sm text-muted-foreground">Pembayaran ini simulasi. Tidak ada uang yang ditarik.</p>
    </div>
  )
}

function Outcome({ icon, title, children, eventId }: { icon: React.ReactNode; title: string; children: React.ReactNode; eventId?: string }) {
  return (
    <div className="rounded-xl bg-muted p-6 md:p-8">
      {icon}
      <p className="mt-4 text-2xl font-semibold tracking-tight">{title}</p>
      <p className="mt-1 text-muted-foreground">{children}</p>
      <div className="mt-6 flex flex-wrap gap-3">
        {eventId && (
          <Link href={`/events/${eventId}`} className={buttonVariants()}>
            Pesan ulang
          </Link>
        )}
        <Link href="/orders" className={buttonVariants({ variant: "outline" })}>
          Lihat pesanan saya
        </Link>
      </div>
    </div>
  )
}

/** Whole seconds until `iso`, ticking once per second. */
function useCountdown(iso: string) {
  const calc = () => Math.max(0, Math.ceil((new Date(iso).getTime() - Date.now()) / 1000))
  const [left, setLeft] = useState(calc)
  useEffect(() => {
    const t = setInterval(() => setLeft(calc()), 1000)
    return () => clearInterval(t)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [iso])
  return left
}

function CheckoutSkeleton() {
  return (
    <div aria-hidden className="mx-auto max-w-3xl animate-pulse px-4 py-10 md:py-16">
      <div className="h-4 w-32 rounded bg-muted" />
      <div className="mt-3 h-12 w-3/4 rounded-lg bg-muted" />
      <div className="mt-10 h-11 rounded-full bg-muted" />
      <div className="mt-10 h-28 rounded-xl bg-muted" />
      <div className="mt-8 h-56 rounded-xl bg-muted" />
    </div>
  )
}
