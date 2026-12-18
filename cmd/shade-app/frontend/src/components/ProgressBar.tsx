import { cn } from './ui'

/** A thin bar filled to percent (0–100). */
export function ProgressBar({ percent, className }: { percent: number; className?: string }) {
  return (
    <div
      role="progressbar"
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={percent}
      className={cn('h-1.5 overflow-hidden rounded-full bg-muted', className)}
    >
      <div className="h-full rounded-full bg-download" style={{ width: `${percent}%` }} />
    </div>
  )
}
