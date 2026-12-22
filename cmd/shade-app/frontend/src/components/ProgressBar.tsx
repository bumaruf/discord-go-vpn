/** A thin bar filled to percent (0–100): the light crosses it while something moves. */
export function ProgressBar({ percent, label }: { percent: number; label: string }) {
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
        className="relative h-full overflow-hidden rounded-full bg-foreground transition-transform duration-200 ease-linear"
        style={{ transform: `translateX(${percent - 100}%)` }}
      >
        <span className="absolute inset-y-0 left-0 w-2/5 animate-sheen bg-linear-to-r from-transparent via-white to-transparent opacity-55" />
      </div>
    </div>
  )
}
