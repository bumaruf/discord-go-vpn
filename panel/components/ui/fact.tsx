import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

/** A label and its value, inside a `dl` grid of two columns. */
export function Fact({
  label,
  mono,
  wide,
  children,
}: {
  label: string
  mono?: boolean
  wide?: boolean
  children: ReactNode
}) {
  return (
    <div className={cn('flex min-w-0 flex-col gap-0.5', wide && 'col-span-full')}>
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd className={cn('text-[13px]/[18px] wrap-anywhere', mono && 'font-mono')}>{children}</dd>
    </div>
  )
}
