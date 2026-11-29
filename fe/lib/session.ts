"use client"

import { useSyncExternalStore } from "react"
import { User, type Session } from "./types"

// The access token lives only in memory (gone on reload; the first 401 refreshes it from the
// httpOnly cookie). localStorage keeps just the user, so the header can render before that refresh.
const KEY = "tiketku.user"
const LEGACY_KEY = "tiketku.session" // held refresh tokens in localStorage; wipe it
const listeners = new Set<() => void>()
let accessToken: string | null = null
let cachedRaw: string | null | undefined
let cached: { user: User } | null = null

if (typeof window !== "undefined") localStorage.removeItem(LEGACY_KEY)

function read(): { user: User } | null {
  const raw = localStorage.getItem(KEY)
  if (raw === cachedRaw) return cached
  cachedRaw = raw
  try {
    const parsed = raw ? User.safeParse(JSON.parse(raw)) : null
    cached = parsed?.success ? { user: parsed.data } : null
  } catch {
    cached = null
  }
  return cached
}

export function getAccessToken(): string | null {
  return accessToken
}

export function setSession(session: Session | null) {
  accessToken = session?.access_token ?? null
  if (session) localStorage.setItem(KEY, JSON.stringify(session.user))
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
export function useSession(): { user: User } | null | undefined {
  return useSyncExternalStore(subscribe, read, () => undefined)
}
