import type { Metadata } from "next"
import { Geist, Geist_Mono } from "next/font/google"
import { SiteHeader } from "@/components/site-header"
import { Providers } from "./providers"
import "./globals.css"

const geistSans = Geist({ variable: "--font-geist-sans", subsets: ["latin"] })
const geistMono = Geist_Mono({ variable: "--font-geist-mono", subsets: ["latin"] })

export const metadata: Metadata = {
  title: { default: "TiketKu", template: "%s · TiketKu" },
  description: "Pesan tiket konser dan seminar, bayar dalam 10 menit, pantau status pesanan secara langsung.",
}

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    <html lang="id" className={`${geistSans.variable} ${geistMono.variable}`}>
      <body className="antialiased">
        <Providers>
          <SiteHeader />
          <main className="min-h-[calc(100dvh-4rem)]">{children}</main>
          <footer className="mx-auto max-w-[1400px] px-4 py-10 text-sm text-muted-foreground md:px-8">
            TiketKu adalah proyek belajar message broker. Pembayaran hanya simulasi.
          </footer>
        </Providers>
      </body>
    </html>
  )
}
