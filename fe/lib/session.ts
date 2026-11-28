"use client"

import { useSyncExternalStore } from "react"
import { Session } from "./types"

const KEY = "tiketku.session"
const listeners = new Set<() => void>()
let cachedRaw: string | null = null
let cached: Session | null = null

// shortcut: tokens live in localStorage (readable by any XSS). Move the refresh token to an httpOnly cookie set by the gateway before going public.
function read(): Session | null {
  const raw = localStorage.getItem(KEY)
  if (raw === cachedRaw) return cached
  cachedRaw = raw
  try {
    const parsed = raw ? Session.safeParse(JSON.parse(raw)) : null
    cached = parsed?.success ? parsed.data : null
  } catch {
    cached = null
  }
  return cached
}

export function getSession(): Session | null {
  return typeof window === "undefined" ? null : read()
}

export function setSession(session: Session | null) {
  if (session) localStorage.setItem(KEY, JSON.stringify(session))
  else localStorage.removeItem(KEY)
  listeners.forEach((l) => l())
}

function subscribe(listener: () => void) {
  listeners.add(listener)
  window.addEventListener("storage", listener)
  return () => {
    listeners.delete(listener)
    window.removeEventListener("storage", listener)
  }
}

/** `undefined` while hydrating (unknown), `null` when logged out. */
export function useSession(): Session | null | undefined {
  return useSyncExternalStore(subscribe, read, () => undefined)
}
