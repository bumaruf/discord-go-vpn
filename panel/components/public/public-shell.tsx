import type { ReactNode } from 'react'
import { BrandMark } from '@/components/ui/brand-mark'

/** The frame of the pages anyone with a link opens: invite, room and email authorization. */
export function PublicShell({ children }: { children: ReactNode }) {
  return (
    <main className="relative flex min-h-screen items-center justify-center overflow-hidden px-4 py-12">
      <div
        aria-hidden
        className="pointer-events-none absolute -top-40 left-1/2 size-[36rem] -translate-x-1/2 rounded-full bg-[radial-gradient(circle,color-mix(in_oklch,var(--chart-1)_22%,transparent),transparent_65%)] blur-3xl animate-gv-drift"
      />
      <div className="relative flex w-full max-w-md flex-col items-center gap-6 animate-gv-rise">
        <div className="flex items-center gap-2 text-sm font-medium">
          <BrandMark />
          Go VPN
        </div>
        {children}
      </div>
    </main>
  )
}
