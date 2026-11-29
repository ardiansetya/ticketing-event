"use client"

import { Ticket } from "@phosphor-icons/react"
import { useQueryClient } from "@tanstack/react-query"
import Link from "next/link"
import { buttonVariants } from "@/components/ui/button"
import { api } from "@/lib/api"
import { setSession, useSession } from "@/lib/session"

export function SiteHeader() {
  const session = useSession()
  const qc = useQueryClient()

  async function logout() {
    // Revoke the refresh token server-side; clear local state even if the request fails.
    await api.logout().catch(() => {})
    setSession(null)
    qc.clear()
    // Hard navigation: a soft push would race the protected page's own redirect to /login.
    window.location.assign("/")
  }

  return (
    <header className="sticky top-0 z-30 border-b border-border/70 bg-background/80 backdrop-blur-md">
      <nav className="mx-auto flex h-16 max-w-[1400px] items-center justify-between gap-4 px-4 md:px-8">
        <Link href="/" className="flex items-center gap-2 text-lg font-semibold tracking-tight">
          <Ticket weight="fill" className="size-6 text-primary" aria-hidden />
          TiketKu
        </Link>

        <div className="flex items-center gap-1 text-sm">
          <Link href="/#events" className={buttonVariants({ variant: "ghost", size: "sm", className: "hidden sm:inline-flex" })}>
            Event
          </Link>
          {session?.user.role === "buyer" && (
            <Link href="/orders" className={buttonVariants({ variant: "ghost", size: "sm" })}>
              Pesanan saya
            </Link>
          )}
          {session?.user.role === "organizer" && (
            <Link href="/organizer/dashboard" className={buttonVariants({ variant: "ghost", size: "sm" })}>
              Dashboard
            </Link>
          )}
          {session === null && (
            <Link href="/login" className={buttonVariants({ variant: "outline", size: "sm", className: "ml-2" })}>
              Masuk
            </Link>
          )}
          {session && (
            <button onClick={logout} className={buttonVariants({ variant: "outline", size: "sm", className: "ml-2" })}>
              Keluar
            </button>
          )}
        </div>
      </nav>
    </header>
  )
}
