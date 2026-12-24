'use client'

import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

export interface SegmentedOption<Value extends string> {
  value: Value
  label: ReactNode
  /** Shown dimmer, after the label. */
  count?: number
}

/** One choice among a few. `stretch` fills a phone's width with equal options, in a single row. */
export function Segmented<Value extends string>({
  label,
  value,
  options,
  onChange,
  stretch = false,
  disabled = false,
}: {
  label: string
  value: Value
  options: SegmentedOption<Value>[]
  onChange: (value: Value) => void
  stretch?: boolean
  disabled?: boolean
}) {
  return (
    <div
      role="group"
      aria-label={label}
      className={cn(
        'inline-flex max-w-full gap-0.5 self-start rounded-lg border bg-card p-[3px]',
        stretch ? 'max-sm:w-full' : 'flex-wrap',
      )}
    >
      {options.map((option) => (
        <button
          key={option.value}
          type="button"
          aria-pressed={option.value === value}
          disabled={disabled}
          onClick={() => onChange(option.value)}
          className={cn(
            'h-[30px] rounded-md px-3 text-[13px] font-medium whitespace-nowrap text-muted-foreground transition-colors outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50 aria-pressed:bg-foreground aria-pressed:text-background max-sm:h-10',
            stretch && 'max-sm:flex-1 max-sm:px-1',
          )}
        >
          {option.label}
          {option.count === undefined ? null : (
            <span className="ml-1 tabular-nums opacity-70">{option.count}</span>
          )}
        </button>
      ))}
    </div>
  )
}
