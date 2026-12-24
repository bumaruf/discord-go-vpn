import { ArrowDown, ArrowUp } from 'lucide-react'
import type { ReactNode } from 'react'
import { formatRate } from '@/lib/format'

/** The current rates, in bits per second. */
export function RatePills({ down, up }: { down: number; up: number }) {
  return (
    <div className="flex flex-wrap gap-2">
      <Pill label="Download" bps={down}>
        <ArrowDown className="size-[13px] text-download" aria-hidden />
      </Pill>
      <Pill label="Upload" bps={up}>
        <ArrowUp className="size-[13px] text-upload" aria-hidden />
      </Pill>
    </div>
  )
}

function Pill({ label, bps, children }: { label: string; bps: number; children: ReactNode }) {
  const { value, unit } = formatRate(bps)
  return (
    <span className="inline-flex h-7 items-center gap-1.5 rounded-full border bg-background px-2.5 font-mono text-xs whitespace-nowrap">
      {children}
      <span className="sr-only">{label}</span>
      {value} {unit}
    </span>
  )
}
