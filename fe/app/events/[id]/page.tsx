"use client"

import { CalendarBlank, MapPin, Minus, Plus } from "@phosphor-icons/react"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { AnimatePresence, motion } from "motion/react"
import Image from "next/image"
import Link from "next/link"
import { useParams, useRouter } from "next/navigation"
import { useState } from "react"
import { QuotaLabel } from "@/components/event-card"
import { FormError } from "@/components/field"
import { Button, buttonVariants } from "@/components/ui/button"
import { api, ApiError } from "@/lib/api"
import { eventDate, eventImage, rupiah } from "@/lib/format"
import { useSession } from "@/lib/session"
import { MAX_TICKETS_PER_ORDER } from "@/lib/types"

export default function EventPage() {
  const { id } = useParams<{ id: string }>()
  const q = useQuery({ queryKey: ["event", id], queryFn: () => api.event(id) })

  if (q.isPending) return <DetailSkeleton />
  if (q.isError)
    return (
      <div className="mx-auto max-w-[1400px] px-4 py-24 md:px-8">
        <h1 className="text-3xl font-semibold tracking-tight">
          {q.error instanceof ApiError && q.error.status === 404 ? "Event tidak ditemukan." : "Event gagal dimuat."}
        </h1>
        <Link href="/#events" className={buttonVariants({ variant: "outline", className: "mt-6" })}>
          Kembali ke daftar event
        </Link>
      </div>
    )

  const event = q.data
  return (
    <div className="mx-auto grid max-w-[1400px] gap-10 px-4 py-10 md:px-8 lg:grid-cols-[1.15fr_1fr] lg:gap-16 lg:py-16">
      <motion.div
        initial={{ opacity: 0, scale: 0.98 }}
        animate={{ opacity: 1, scale: 1 }}
        transition={{ duration: 0.8, ease: [0.16, 1, 0.3, 1] }}
        className="lg:sticky lg:top-24 lg:self-start"
      >
        <div className="relative aspect-[4/3] overflow-hidden rounded-xl bg-muted lg:aspect-[4/5]">
          <Image
            src={eventImage(event.id, 1400, 1750)}
            alt={`Suasana ${event.name}`}
            fill
            priority
            sizes="(min-width: 1024px) 52vw, 100vw"
            className="object-cover"
          />
        </div>
      </motion.div>

      <motion.div
        initial={{ opacity: 0, y: 20 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.7, delay: 0.1, ease: [0.16, 1, 0.3, 1] }}
        className="lg:py-6"
      >
        <h1 className="text-4xl leading-[1.05] font-semibold tracking-tighter text-balance md:text-6xl">{event.name}</h1>
        <dl className="mt-8 grid gap-3 text-base">
          <div className="flex items-center gap-3">
            <dt className="sr-only">Waktu</dt>
            <CalendarBlank className="size-5 text-muted-foreground" aria-hidden />
            <dd>{eventDate(event.starts_at)}</dd>
          </div>
          <div className="flex items-center gap-3">
            <dt className="sr-only">Lokasi</dt>
            <MapPin className="size-5 text-muted-foreground" aria-hidden />
            <dd>{event.venue}</dd>
          </div>
        </dl>

        <div className="mt-10 rounded-xl border border-border p-6 md:p-8">
          <div className="flex items-baseline justify-between gap-4">
            <p className="font-mono text-2xl font-medium tabular-nums">
              {rupiah(event.price)}
              <span className="ml-1 font-sans text-base font-normal text-muted-foreground">/ tiket</span>
            </p>
            <QuotaLabel event={event} className="text-sm" />
          </div>
          <OrderForm eventId={event.id} price={event.price} remaining={event.remaining} />
        </div>
      </motion.div>
    </div>
  )
}

function OrderForm({ eventId, price, remaining }: { eventId: string; price: number; remaining: number }) {
  const session = useSession()
  const router = useRouter()
  const qc = useQueryClient()
  const max = Math.min(MAX_TICKETS_PER_ORDER, remaining)
  const [qty, setQty] = useState(1)
  // One key per purchase attempt: double clicks and retries resolve to the same order.
  const [idemKey, setIdemKey] = useState(() => crypto.randomUUID())

  const order = useMutation({
    mutationFn: () => api.createOrder(eventId, qty, idemKey),
    onSuccess: ({ order_id }) => {
      qc.invalidateQueries({ queryKey: ["events"] })
      router.push(`/checkout/${order_id}`)
    },
    onError: (err) => {
      if (err instanceof ApiError && err.code === "STOCK_NOT_ENOUGH") qc.invalidateQueries({ queryKey: ["event", eventId] })
      // Keep the key on network/5xx errors: the order may exist, and a retry must return it, not a second one.
      if (err instanceof ApiError && err.status < 500) setIdemKey(crypto.randomUUID())
    },
  })

  function change(next: number) {
    setQty(next)
    setIdemKey(crypto.randomUUID())
    order.reset()
  }

  if (remaining === 0)
    return <p className="mt-6 text-muted-foreground">Tiket untuk event ini sudah habis terjual.</p>

  return (
    <div className="mt-8 grid gap-6">
      <div className="flex items-center justify-between gap-4">
        <span id="qty-label" className="text-sm font-medium">
          Jumlah tiket
        </span>
        <div role="group" aria-labelledby="qty-label" className="flex items-center gap-1 rounded-full border border-border p-1">
          <Button variant="ghost" size="sm" className="w-9 px-0" aria-label="Kurangi" disabled={qty <= 1} onClick={() => change(qty - 1)}>
            <Minus weight="bold" aria-hidden />
          </Button>
          <span className="w-8 text-center font-mono text-lg tabular-nums" aria-live="polite">
            {qty}
          </span>
          <Button variant="ghost" size="sm" className="w-9 px-0" aria-label="Tambah" disabled={qty >= max} onClick={() => change(qty + 1)}>
            <Plus weight="bold" aria-hidden />
          </Button>
        </div>
      </div>

      <div className="flex items-baseline justify-between border-t border-border pt-6">
        <span className="text-muted-foreground">Total</span>
        <AnimatePresence mode="popLayout" initial={false}>
          <motion.span
            key={qty}
            initial={{ opacity: 0, y: -10 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: 10 }}
            transition={{ type: "spring", stiffness: 300, damping: 26 }}
            className="font-mono text-2xl font-medium tabular-nums"
          >
            {rupiah(qty * price)}
          </motion.span>
        </AnimatePresence>
      </div>

      <FormError message={order.error?.message} />

      {session === null && (
        <Link href={`/login?next=/events/${eventId}`} className={buttonVariants({ size: "lg", className: "w-full" })}>
          Masuk untuk memesan
        </Link>
      )}
      {session?.user.role === "organizer" && (
        <p className="text-sm text-muted-foreground">Akun organizer tidak bisa membeli tiket. Masuk dengan akun pembeli.</p>
      )}
      {(session === undefined || session?.user.role === "buyer") && (
        <Button size="lg" className="w-full" disabled={!session || order.isPending} onClick={() => order.mutate()}>
          {order.isPending ? "Mengunci kursi..." : "Pesan tiket"}
        </Button>
      )}
      <p className="text-sm text-muted-foreground">Kursi ditahan 10 menit setelah dipesan. Bayar sebelum waktunya habis.</p>
    </div>
  )
}

function DetailSkeleton() {
  return (
    <div aria-hidden className="mx-auto grid max-w-[1400px] animate-pulse gap-10 px-4 py-10 md:px-8 lg:grid-cols-[1.15fr_1fr] lg:gap-16 lg:py-16">
      <div className="aspect-[4/3] rounded-xl bg-muted lg:aspect-[4/5]" />
      <div className="lg:py-6">
        <div className="h-14 w-4/5 rounded-lg bg-muted" />
        <div className="mt-8 h-5 w-1/2 rounded bg-muted" />
        <div className="mt-3 h-5 w-1/3 rounded bg-muted" />
        <div className="mt-10 h-64 rounded-xl bg-muted" />
      </div>
    </div>
  )
}
