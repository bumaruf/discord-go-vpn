import type { NextConfig } from 'next'
import { initOpenNextCloudflareForDev } from '@opennextjs/cloudflare'

const nextConfig: NextConfig = {
  // Pages of the v1 area (docs/legacy.md).
  redirects: async () => [
    { source: '/dashboard/v1', destination: '/dashboard/invites', permanent: false },
    { source: '/dashboard/v1/devices', destination: '/dashboard/peers', permanent: false },
    { source: '/dashboard/v1/:path+', destination: '/dashboard', permanent: false },
  ],
  headers: async () => [
    {
      source: '/:path*',
      headers: [
        { key: 'Content-Security-Policy', value: "frame-ancestors 'none'" },
        { key: 'X-Content-Type-Options', value: 'nosniff' },
        // Not no-referrer, which empties the Origin that Server Actions check.
        { key: 'Referrer-Policy', value: 'same-origin' },
      ],
    },
  ],
}

export default nextConfig

// Gives `next dev` the bindings in wrangler.jsonc. Dev only: proxy.test.ts imports this file, and
// the call there leaves a rejection behind outside Next.
if (process.env.NODE_ENV === 'development') {
  initOpenNextCloudflareForDev()
}
