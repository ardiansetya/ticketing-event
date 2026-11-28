"use client"

import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { ReactLenis, type LenisRef } from "lenis/react"
import { cancelFrame, frame, MotionConfig, useReducedMotion } from "motion/react"
import { useEffect, useRef, useState } from "react"
import { ApiError } from "@/lib/api"

function SmoothScroll() {
  const lenisRef = useRef<LenisRef>(null)

  useEffect(() => {
    // Drive Lenis from Motion's frame loop so scroll and animations share one rAF.
    function update({ timestamp }: { timestamp: number }) {
      lenisRef.current?.lenis?.raf(timestamp)
    }
    frame.update(update, true)
    return () => cancelFrame(update)
  }, [])

  return <ReactLenis root ref={lenisRef} options={{ autoRaf: false, lerp: 0.12 }} />
}

export function Providers({ children }: { children: React.ReactNode }) {
  const reduce = useReducedMotion()
  const [client] = useState(
    () =>
      new QueryClient({
        defaultOptions: {
          queries: {
            staleTime: 15_000,
            retry: (count, err) => !(err instanceof ApiError && err.status < 500) && count < 2,
          },
        },
      })
  )

  return (
    <QueryClientProvider client={client}>
      <MotionConfig reducedMotion="user">
        {!reduce && <SmoothScroll />}
        {children}
      </MotionConfig>
    </QueryClientProvider>
  )
}
