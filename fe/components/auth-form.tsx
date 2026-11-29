"use client"

import { useMutation } from "@tanstack/react-query"
import { motion } from "motion/react"
import Image from "next/image"
import Link from "next/link"
import { useRouter } from "next/navigation"
import { useState } from "react"
import { z } from "zod"
import { Field, FormError } from "@/components/field"
import { Button } from "@/components/ui/button"
import { api } from "@/lib/api"
import { setSession } from "@/lib/session"
import { Credentials, Registration, type Role } from "@/lib/types"
import { safeNext } from "@/lib/use-require-role"
import { cn } from "@/lib/utils"

type Errors = Partial<Record<"email" | "password" | "role", string>>

export function AuthForm({ mode }: { mode: "login" | "register" }) {
  const router = useRouter()
  const [errors, setErrors] = useState<Errors>({})
  const [role, setRole] = useState<Role>("buyer")

  const submit = useMutation({
    mutationFn: (v: { email: string; password: string; role: Role }) =>
      mode === "login" ? api.login(v.email, v.password) : api.register(v.email, v.password, v.role),
    onSuccess: (session) => {
      setSession(session)
      router.replace(safeNext(session.user.role === "organizer" ? "/organizer/dashboard" : "/"))
    },
  })

  function onSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const raw = { ...Object.fromEntries(new FormData(e.currentTarget)), role }
    const parsed = (mode === "login" ? Credentials : Registration).safeParse(raw)
    if (!parsed.success) {
      const f = z.flattenError(parsed.error).fieldErrors as Record<string, string[] | undefined>
      setErrors({ email: f.email?.[0], password: f.password?.[0], role: f.role?.[0] })
      return
    }
    setErrors({})
    submit.mutate({ ...parsed.data, role })
  }

  const isLogin = mode === "login"
  return (
    <div className="mx-auto grid max-w-[1400px] gap-10 px-4 py-10 md:px-8 lg:grid-cols-2 lg:gap-16 lg:py-16">
      <motion.div
        initial={{ opacity: 0, y: 16 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.6, ease: [0.16, 1, 0.3, 1] }}
        className="w-full max-w-md lg:py-10"
      >
        <h1 className="text-4xl font-semibold tracking-tighter md:text-5xl">{isLogin ? "Masuk" : "Buat akun"}</h1>
        <p className="mt-3 text-muted-foreground">
          {isLogin ? "Belum punya akun? " : "Sudah punya akun? "}
          <Link href={isLogin ? "/register" : "/login"} className="font-medium text-foreground underline underline-offset-4">
            {isLogin ? "Daftar" : "Masuk"}
          </Link>
        </p>

        <form onSubmit={onSubmit} noValidate className="mt-10 grid gap-5">
          <Field label="Email" name="email" type="email" autoComplete="email" error={errors.email} />
          <Field
            label="Password"
            name="password"
            type="password"
            autoComplete={isLogin ? "current-password" : "new-password"}
            hint={isLogin ? undefined : "Minimal 8 karakter."}
            error={errors.password}
          />

          {!isLogin && (
            <fieldset className="grid gap-2">
              <legend className="mb-2 text-sm font-medium">Saya ingin</legend>
              <div className="grid grid-cols-2 gap-2">
                {(["buyer", "organizer"] as const).map((r) => (
                  <label
                    key={r}
                    className={cn(
                      "flex h-11 cursor-pointer items-center justify-center rounded-full border text-sm font-medium transition-colors has-focus-visible:ring-3 has-focus-visible:ring-ring/50",
                      role === r ? "border-foreground bg-foreground text-background" : "border-border hover:bg-muted"
                    )}
                  >
                    <input type="radio" name="role" value={r} checked={role === r} onChange={() => setRole(r)} className="sr-only" />
                    {r === "buyer" ? "Membeli tiket" : "Membuat event"}
                  </label>
                ))}
              </div>
            </fieldset>
          )}

          <FormError message={submit.error?.message} />
          <Button type="submit" size="lg" disabled={submit.isPending} className="mt-2">
            {submit.isPending ? "Memproses..." : isLogin ? "Masuk" : "Daftar"}
          </Button>
          {isLogin && process.env.NODE_ENV === "development" && (
            <p className="text-sm text-muted-foreground">
              Akun dev: <span className="font-mono">pembeli@tiketku.test</span> atau{" "}
              <span className="font-mono">organizer@tiketku.test</span>, password <span className="font-mono">password123</span>.
            </p>
          )}
        </form>
      </motion.div>

      <div className="relative hidden overflow-hidden rounded-xl bg-muted lg:block lg:min-h-[640px]">
        <Image
          src={`https://picsum.photos/seed/tiketku-${mode}-crowd/1200/1400`}
          alt="Penonton di depan panggung konser"
          fill
          priority
          sizes="50vw"
          className="object-cover"
        />
      </div>
    </div>
  )
}
