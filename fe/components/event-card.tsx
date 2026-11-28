"use client"

import { motion } from "motion/react"
import Image from "next/image"
import Link from "next/link"
import { eventImage, rupiah, shortDate } from "@/lib/format"
import type { Event } from "@/lib/types"
import { cn } from "@/lib/utils"

export function QuotaLabel({ event, className }: { event: Pick<Event, "remaining" | "quota">; className?: string }) {
  const { remaining, quota } = event
  if (remaining === 0) return <span className={cn("text-destructive", className)}>Habis terjual</span>
  const low = remaining / quota <= 0.1
  return (
    <span className={cn(low ? "font-medium text-foreground" : "text-muted-foreground", className)}>
      {low ? "Hampir habis, " : ""}sisa <span className="font-mono tabular-nums">{remaining.toLocaleString("id-ID")}</span> dari{" "}
      <span className="font-mono tabular-nums">{quota.toLocaleString("id-ID")}</span>
    </span>
  )
}

export function EventCard({ event, wide, index }: { event: Event; wide: boolean; index: number }) {
  const soldOut = event.remaining === 0
  return (
    <motion.article
      initial={{ opacity: 0, y: 28 }}
      whileInView={{ opacity: 1, y: 0 }}
      viewport={{ once: true, amount: 0.25 }}
      transition={{ duration: 0.7, delay: (index % 2) * 0.08, ease: [0.16, 1, 0.3, 1] }}
      className="group"
    >
      <Link href={`/events/${event.id}`} className="block rounded-xl outline-none focus-visible:ring-3 focus-visible:ring-ring/50">
        <div className={cn("relative overflow-hidden rounded-xl bg-muted", wide ? "aspect-[16/9]" : "aspect-[4/3] lg:aspect-[4/5]")}>
          <Image
            src={eventImage(event.id, wide ? 1600 : 900, wide ? 900 : 1100)}
            alt={`Suasana ${event.name}`}
            fill
            sizes={wide ? "(min-width: 1024px) 66vw, 100vw" : "(min-width: 1024px) 33vw, 100vw"}
            className={cn(
              "object-cover transition-transform duration-700 ease-[cubic-bezier(0.16,1,0.3,1)] group-hover:scale-[1.04]",
              soldOut && "grayscale"
            )}
          />
        </div>
        <div className="mt-4 flex items-start justify-between gap-6">
          <div className="min-w-0">
            <p className="font-mono text-sm text-muted-foreground">{shortDate(event.starts_at)}</p>
            <h3 className={cn("mt-1 font-semibold tracking-tight text-balance", wide ? "text-2xl md:text-3xl" : "text-xl")}>
              {event.name}
            </h3>
            <p className="mt-1 text-sm text-muted-foreground">{event.venue}</p>
          </div>
          <div className="shrink-0 text-right text-sm">
            <p className="font-mono font-medium tabular-nums">{rupiah(event.price)}</p>
            <QuotaLabel event={event} className="mt-1 block" />
          </div>
        </div>
      </Link>
    </motion.article>
  )
}

export function EventCardSkeleton({ wide }: { wide: boolean }) {
  return (
    <div aria-hidden className="animate-pulse">
      <div className={cn("rounded-xl bg-muted", wide ? "aspect-[16/9]" : "aspect-[4/3] lg:aspect-[4/5]")} />
      <div className="mt-4 h-4 w-20 rounded bg-muted" />
      <div className="mt-2 h-6 w-2/3 rounded bg-muted" />
    </div>
  )
}
