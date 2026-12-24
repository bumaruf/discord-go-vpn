import { cn } from '@/lib/utils'

/** How much of a limit is taken. `label` reads the whole sentence, since the bar has no text. */
export function Meter({
  label,
  percent,
  warning = false,
}: {
  label: string
  percent: number
  warning?: boolean
}) {
  return (
    <div role="img" aria-label={label} className="h-1.5 overflow-hidden rounded-full bg-border">
      <span
        className={cn('block h-full rounded-full', warning ? 'bg-warning' : 'bg-foreground')}
        style={{ width: `${Math.min(Math.max(percent, 0), 100)}%` }}
      />
    </div>
  )
}
