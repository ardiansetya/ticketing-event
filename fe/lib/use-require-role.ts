"use client"

import { usePathname, useRouter } from "next/navigation"
import { useEffect } from "react"
import { useSession } from "./session"
import type { Role } from "./types"

/** Redirects away unless the session has `role`. Returns the session once allowed, `undefined` until then. */
export function useRequireRole(role: Role) {
  const session = useSession()
  const router = useRouter()
  const pathname = usePathname()

  useEffect(() => {
    if (session === null) router.replace(`/login?next=${encodeURIComponent(pathname)}`)
    else if (session && session.user.role !== role) router.replace("/")
  }, [session, role, router, pathname])

  return session?.user.role === role ? session : undefined
}

/** Only same-origin paths, so ?next= can't be used as an open redirect. */
export function safeNext(fallback: string) {
  const next = new URLSearchParams(window.location.search).get("next")
  return next && next.startsWith("/") && !next.startsWith("//") ? next : fallback
}
