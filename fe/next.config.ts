import type { NextConfig } from "next"

const nextConfig: NextConfig = {
  images: {
    // placeholder photography until events carry real images
    remotePatterns: [
      { protocol: "https", hostname: "picsum.photos" },
      { protocol: "https", hostname: "fastly.picsum.photos" },
    ],
  },
}

export default nextConfig
