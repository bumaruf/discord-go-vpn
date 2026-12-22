import { cn } from './cn'

/** A thin bar filled to percent (0–100): the light crosses it while something moves; stopped, it is red. */
export function ProgressBar({ percent, label, stopped }: { percent: number; label: string; stopped?: boolean }) {
  return (
    <div
      role="progressbar"
      aria-label={label}
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={percent}
      className="h-2 overflow-hidden rounded-full bg-surface-raised"
    >
      <div
        className={cn(
          'relative h-full overflow-hidden rounded-full transition-transform duration-200 ease-linear',
          stopped ? 'bg-destructive/70' : 'bg-foreground',
        )}
        style={{ transform: `translateX(${percent - 100}%)` }}
      >
        {!stopped && (
          <span className="absolute inset-y-0 left-0 w-2/5 animate-sheen bg-linear-to-r from-transparent via-white to-transparent opacity-55" />
        )}
      </div>
    </div>
  )
}
