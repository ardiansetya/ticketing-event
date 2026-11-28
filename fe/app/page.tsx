"use client"

import { ArrowDown, ArrowLeft, ArrowRight } from "@phosphor-icons/react"
import { keepPreviousData, useQuery } from "@tanstack/react-query"
import { motion, useReducedMotion, useScroll, useTransform } from "motion/react"
import Image from "next/image"
import Link from "next/link"
import { useEffect, useRef, useState } from "react"
import { EventCard, EventCardSkeleton } from "@/components/event-card"
import { StatusTrack } from "@/components/status-track"
import { Button, buttonVariants } from "@/components/ui/button"
import { api } from "@/lib/api"
import { eventDate, eventImage } from "@/lib/format"
import type { OrderStatus } from "@/lib/types"
import { cn } from "@/lib/utils"

const PAGE_SIZE = 6
const ease = [0.16, 1, 0.3, 1] as const

export default function Home() {
  return (
    <>
      <Hero />
      <EventList />
      <LiveStatus />
    </>
  )
}

function Hero() {
  const featured = useQuery({ queryKey: ["events", 1], queryFn: () => api.events(1, PAGE_SIZE) })
  const pick = featured.data?.items.find((e) => e.remaining > 0) ?? featured.data?.items[0]
  const ref = useRef<HTMLDivElement>(null)
  const { scrollYProgress } = useScroll({ target: ref, offset: ["start start", "end start"] })
  const y = useTransform(scrollYProgress, [0, 1], ["0%", "12%"])
  const words = ["Kursimu", "aman", "sebelum", "kuota", "habis."]

  return (
    <section ref={ref} className="mx-auto grid max-w-[1400px] gap-10 px-4 pt-10 pb-16 md:px-8 lg:min-h-[calc(100dvh-4rem)] lg:grid-cols-[1.2fr_1fr] lg:items-center lg:gap-16 lg:pt-12">
      <div>
        <h1 className="text-5xl leading-[1.02] font-semibold tracking-tighter md:text-6xl">
          {words.map((w, i) => (
            <motion.span
              key={w}
              className="inline-block pr-[0.22em]"
              initial={{ opacity: 0, y: "0.4em" }}
              animate={{ opacity: 1, y: 0 }}
              transition={{ duration: 0.8, delay: 0.05 + i * 0.07, ease }}
            >
              {w}
            </motion.span>
          ))}
        </h1>
        <motion.p
          className="mt-6 max-w-[46ch] text-lg leading-relaxed text-muted-foreground"
          initial={{ opacity: 0, y: 12 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ duration: 0.7, delay: 0.45, ease }}
        >
          Pesan sampai 4 tiket, bayar dalam 10 menit, dan lihat status pesananmu berubah langsung tanpa refresh.
        </motion.p>
        <motion.div
          className="mt-8 flex flex-wrap gap-3"
          initial={{ opacity: 0, y: 12 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ duration: 0.7, delay: 0.55, ease }}
        >
          <Link href="#events" className={buttonVariants({ size: "lg" })}>
            Lihat event <ArrowDown weight="bold" aria-hidden />
          </Link>
          <Link href="/organizer/dashboard" className={buttonVariants({ size: "lg", variant: "outline" })}>
            Buat event
          </Link>
        </motion.div>
      </div>

      <motion.figure
        initial={{ opacity: 0, clipPath: "inset(12% 8% 12% 8%)" }}
        animate={{ opacity: 1, clipPath: "inset(0% 0% 0% 0%)" }}
        transition={{ duration: 1.1, delay: 0.15, ease }}
      >
        <div className="relative aspect-[4/3] overflow-hidden rounded-xl bg-muted lg:aspect-square lg:max-h-[calc(100dvh-12rem)] lg:w-full">
          {pick && (
            <motion.div style={{ y }} className="absolute -inset-y-[8%] inset-x-0">
              <Image
                src={eventImage(pick.id, 1400, 1700)}
                alt={`Suasana ${pick.name}`}
                fill
                priority
                sizes="(min-width: 1024px) 48vw, 100vw"
                className="object-cover"
              />
            </motion.div>
          )}
        </div>
        {pick && (
          <figcaption className="mt-4 flex flex-col gap-1 text-sm sm:flex-row sm:items-baseline sm:justify-between sm:gap-4">
            <Link href={`/events/${pick.id}`} className="font-medium underline-offset-4 hover:underline">
              {pick.name}
            </Link>
            <span className="shrink-0 text-muted-foreground">{eventDate(pick.starts_at)}</span>
          </figcaption>
        )}
      </motion.figure>
    </section>
  )
}

function EventList() {
  const [page, setPage] = useState(1)
  const q = useQuery({
    queryKey: ["events", page],
    queryFn: () => api.events(page, PAGE_SIZE),
    placeholderData: keepPreviousData,
  })
  const items = q.data?.items ?? []
  const pages = q.data ? Math.max(1, Math.ceil(q.data.total / q.data.limit)) : 1

  return (
    <section id="events" className="mx-auto max-w-[1400px] scroll-mt-20 px-4 py-16 md:px-8 md:py-24">
      <h2 className="text-3xl font-semibold tracking-tight md:text-5xl">Event mendatang</h2>

      {q.isError && (
        <div className="mt-10 rounded-xl border border-border p-8">
          <p className="font-medium">Daftar event gagal dimuat.</p>
          <p className="mt-1 text-sm text-muted-foreground">{q.error.message}</p>
          <Button variant="outline" className="mt-4" onClick={() => q.refetch()}>
            Coba lagi
          </Button>
        </div>
      )}

      {q.isSuccess && items.length === 0 && (
        <div className="mt-10 rounded-xl bg-muted p-10">
          <p className="text-lg font-medium">Belum ada event.</p>
          <p className="mt-1 text-muted-foreground">Organizer bisa membuat event pertama dari dashboard.</p>
          <Link href="/organizer/dashboard" className={buttonVariants({ variant: "outline", className: "mt-5" })}>
            Buat event
          </Link>
        </div>
      )}

      {(q.isPending || items.length > 0) && (
        <div className={cn("mt-10 grid gap-x-6 gap-y-14 md:grid-cols-2 lg:grid-cols-3", q.isPlaceholderData && "opacity-60")}>
          {(q.isPending ? Array.from({ length: PAGE_SIZE }, () => null) : items).map((event, i, all) => {
            const span = cellSpan(i, all.length)
            return (
              <div key={event?.id ?? i} className={span.className}>
                {event ? <EventCard event={event} wide={span.wide} index={i} /> : <EventCardSkeleton wide={span.wide} />}
              </div>
            )
          })}
        </div>
      )}

      {pages > 1 && (
        <div className="mt-14 flex items-center justify-between">
          <Button variant="outline" disabled={page === 1} onClick={() => setPage((p) => p - 1)}>
            <ArrowLeft aria-hidden /> Sebelumnya
          </Button>
          <span className="font-mono text-sm text-muted-foreground tabular-nums">
            {page} / {pages}
          </span>
          <Button variant="outline" disabled={page >= pages} onClick={() => setPage((p) => p + 1)}>
            Berikutnya <ArrowRight aria-hidden />
          </Button>
        </div>
      )}
    </section>
  )
}

/** Rows of two on desktop: one wide + one narrow, alternating sides. A lone last item spans the full row. */
function cellSpan(i: number, total: number) {
  const lone = i === total - 1 && total % 2 === 1
  if (lone) return { wide: true, className: "md:col-span-2 lg:col-span-3" }
  const wide = i % 2 === Math.floor(i / 2) % 2
  return { wide, className: wide ? "lg:col-span-2" : "" }
}

const DEMO: OrderStatus[] = ["PENDING", "RESERVED", "PAID"]

function LiveStatus() {
  const reduce = useReducedMotion()
  const [step, setStep] = useState(reduce ? 2 : 0)

  useEffect(() => {
    if (reduce) return
    const t = setInterval(() => setStep((s) => (s + 1) % DEMO.length), 1800)
    return () => clearInterval(t)
  }, [reduce])

  return (
    <section className="bg-muted/70">
      <div className="mx-auto grid max-w-[1400px] gap-10 px-4 py-20 md:px-8 md:py-28 lg:grid-cols-[1fr_1.2fr] lg:items-center">
        <motion.div
          initial={{ opacity: 0, y: 24 }}
          whileInView={{ opacity: 1, y: 0 }}
          viewport={{ once: true, amount: 0.4 }}
          transition={{ duration: 0.7, ease }}
        >
          <h2 className="text-3xl font-semibold tracking-tight text-balance md:text-5xl">Status pesanan bergerak sendiri.</h2>
          <p className="mt-5 max-w-[52ch] text-lg leading-relaxed text-muted-foreground">
            Setelah kamu memesan, halaman checkout menerima kabar dari server begitu kursi terkunci dan pembayaran
            dikonfirmasi.
          </p>
        </motion.div>
        <div className="rounded-xl bg-background p-5 md:p-8">
          <StatusTrack status={DEMO[step]} layoutId="demo-pill" />
        </div>
      </div>
    </section>
  )
}
