"use client"

import { useMutation, useQueries, useQuery, useQueryClient } from "@tanstack/react-query"
import { AnimatePresence, motion } from "motion/react"
import Image from "next/image"
import Link from "next/link"
import { useState } from "react"
import { z } from "zod"
import { Field, FormError } from "@/components/field"
import { Button } from "@/components/ui/button"
import { api } from "@/lib/api"
import { eventImage, rupiah, shortDate } from "@/lib/format"
import { useRequireRole } from "@/lib/use-require-role"
import { NewEvent, type Event, type EventStats } from "@/lib/types"

const STATS_POLL_MS = 5000

export default function OrganizerDashboard() {
  const session = useRequireRole("organizer")
  // shortcut: the PRD has no "my events" endpoint, so filter the first 50 public events. Add GET /organizer/events when the list grows.
  const events = useQuery({ queryKey: ["events", "all"], queryFn: () => api.events(1, 50), enabled: !!session })
  const mine = events.data?.items.filter((e) => e.organizer_id === session?.user.id) ?? []
  // shortcut: polls the P1 stats endpoint every 5s; switch to SSE once the analytics service pushes updates.
  const stats = useQueries({
    queries: mine.map((e) => ({
      queryKey: ["stats", e.id],
      queryFn: () => api.stats(e.id),
      retry: false,
      // stop polling once the endpoint errors (e.g. 501 until the analytics service exists)
      refetchInterval: (q: { state: { status: string } }) => (q.state.status === "error" ? false : STATS_POLL_MS),
    })),
  })

  return (
    <div className="mx-auto max-w-[1400px] px-4 py-10 md:px-8 md:py-16">
      <h1 className="text-4xl font-semibold tracking-tighter md:text-6xl">Dashboard organizer</h1>

      <div className="mt-12 grid gap-12 lg:grid-cols-[minmax(0,1fr)_400px] lg:gap-16">
        <section aria-labelledby="my-events">
          <h2 id="my-events" className="text-2xl font-semibold tracking-tight">
            Penjualan event kamu
          </h2>

          {(!session || events.isPending) && (
            <div aria-hidden className="mt-6 grid animate-pulse gap-4">
              {[0, 1, 2].map((i) => (
                <div key={i} className="h-40 rounded-xl bg-muted" />
              ))}
            </div>
          )}
          {events.isError && <FormError message="Daftar event gagal dimuat." />}
          {events.isSuccess && mine.length === 0 && (
            <div className="mt-6 rounded-xl bg-muted p-8">
              <p className="font-medium">Kamu belum punya event.</p>
              <p className="mt-1 text-muted-foreground">Isi formulir di samping untuk mulai menjual tiket.</p>
            </div>
          )}

          <ul className="mt-6 grid gap-4">
            <AnimatePresence initial={false}>
              {mine.map((e, i) => (
                <motion.li
                  key={e.id}
                  layout
                  initial={{ opacity: 0, y: 16 }}
                  animate={{ opacity: 1, y: 0 }}
                  transition={{ duration: 0.5, ease: [0.16, 1, 0.3, 1] }}
                >
                  <EventSales event={e} stats={stats[i]?.data} />
                </motion.li>
              ))}
            </AnimatePresence>
          </ul>
        </section>

        <aside className="lg:sticky lg:top-24 lg:self-start">
          <CreateEventForm />
        </aside>
      </div>
    </div>
  )
}

function EventSales({ event, stats }: { event: Event; stats?: EventStats }) {
  const taken = event.quota - event.remaining
  return (
    <div className="grid gap-5 rounded-xl border border-border p-4 sm:grid-cols-[120px_1fr] sm:p-5">
      <div className="relative hidden aspect-square overflow-hidden rounded-lg bg-muted sm:block">
        <Image src={eventImage(event.id, 300, 300)} alt="" fill sizes="120px" className="object-cover" />
      </div>
      <div className="min-w-0">
        <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
          <Link href={`/events/${event.id}`} className="truncate text-lg font-medium underline-offset-4 hover:underline">
            {event.name}
          </Link>
          <span className="font-mono text-sm text-muted-foreground">{shortDate(event.starts_at)}</span>
        </div>
        <dl className="mt-4 grid grid-cols-2 gap-4 sm:grid-cols-4">
          <Stat label="Kursi terisi" value={`${taken.toLocaleString("id-ID")} / ${event.quota.toLocaleString("id-ID")}`} />
          <Stat label="Tiket lunas" value={stats ? stats.sold.toLocaleString("id-ID") : "-"} />
          <Stat label="Pendapatan" value={stats ? rupiah(stats.revenue) : "-"} />
          <Stat
            label="Menunggu bayar"
            value={stats ? (stats.orders.RESERVED + stats.orders.PENDING).toLocaleString("id-ID") : "-"}
          />
        </dl>
      </div>
    </div>
  )
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <dt className="text-sm text-muted-foreground">{label}</dt>
      <dd className="mt-1 font-mono text-base tabular-nums">{value}</dd>
    </div>
  )
}

type Errors = Partial<Record<keyof NewEvent, string[]>>

function CreateEventForm() {
  const qc = useQueryClient()
  const [errors, setErrors] = useState<Errors>({})
  const [formKey, setFormKey] = useState(0)

  const create = useMutation({
    mutationFn: api.createEvent,
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["events"] })
      setFormKey((k) => k + 1) // reset the uncontrolled form
    },
  })

  function onSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const parsed = NewEvent.safeParse(Object.fromEntries(new FormData(e.currentTarget)))
    if (!parsed.success) {
      setErrors(z.flattenError(parsed.error).fieldErrors)
      return
    }
    setErrors({})
    create.mutate(parsed.data)
  }

  const err = (k: keyof NewEvent) => errors[k]?.[0]

  return (
    <form key={formKey} onSubmit={onSubmit} noValidate className="grid gap-5 rounded-xl bg-muted/70 p-6">
      <h2 className="text-2xl font-semibold tracking-tight">Buat event</h2>
      <Field label="Nama event" name="name" error={err("name")} />
      <Field label="Venue" name="venue" error={err("venue")} />
      <Field label="Tanggal dan jam mulai" name="starts_at" type="datetime-local" error={err("starts_at")} />
      <div className="grid grid-cols-2 gap-4">
        <Field label="Harga (Rp)" name="price" type="number" inputMode="numeric" min={0} step={1000} error={err("price")} />
        <Field label="Kuota" name="quota" type="number" inputMode="numeric" min={1} error={err("quota")} />
      </div>
      <FormError message={create.error?.message} />
      {create.isSuccess && (
        <p role="status" className="text-sm">
          Event dibuat dan sudah tampil di daftar.
        </p>
      )}
      <Button type="submit" size="lg" disabled={create.isPending}>
        {create.isPending ? "Menyimpan..." : "Simpan event"}
      </Button>
    </form>
  )
}
