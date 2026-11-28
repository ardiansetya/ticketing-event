const rupiahFmt = new Intl.NumberFormat("id-ID", { style: "currency", currency: "IDR", maximumFractionDigits: 0 })
const dateFmt = new Intl.DateTimeFormat("id-ID", {
  weekday: "short",
  day: "numeric",
  month: "long",
  year: "numeric",
  hour: "2-digit",
  minute: "2-digit",
  timeZone: "Asia/Jakarta",
})
const shortDateFmt = new Intl.DateTimeFormat("id-ID", { day: "numeric", month: "short", timeZone: "Asia/Jakarta" })

export const rupiah = (n: number) => rupiahFmt.format(n)
export const eventDate = (iso: string) => `${dateFmt.format(new Date(iso))} WIB`
export const shortDate = (iso: string) => shortDateFmt.format(new Date(iso))

// The PRD event model has no image field; derive a stable placeholder per event.
export const eventImage = (id: string, w = 1200, h = 900) => `https://picsum.photos/seed/tiketku-${id}/${w}/${h}`

export const STATUS_LABEL = {
  PENDING: "Mengunci kursi",
  RESERVED: "Menunggu pembayaran",
  PAID: "Lunas",
  EXPIRED: "Kedaluwarsa",
  FAILED: "Gagal",
} as const
