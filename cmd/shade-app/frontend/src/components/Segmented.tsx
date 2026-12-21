import { onSegmentKey, reachableSegment, segmentTrack, type Segment } from './segments'
import { cn } from './cn'

/** One choice among a few, all in sight. labelledBy is the id of its name on screen. */
export function Segmented<T extends string | number>({
  options,
  value,
  onChange,
  labelledBy,
  mono,
}: {
  options: Segment<T>[]
  value: T
  onChange: (value: T) => void
  labelledBy: string
  mono?: boolean
}) {
  const reachable = reachableSegment(options, value)
  return (
    <div
      role="radiogroup"
      aria-labelledby={labelledBy}
      onKeyDown={onSegmentKey(options, value, onChange)}
      className={cn(segmentTrack, 'self-start')}
    >
      {options.map((o) => (
        <button
          key={o.value}
          type="button"
          role="radio"
          aria-checked={o.value === value}
          disabled={o.disabled}
          tabIndex={o.value === reachable ? 0 : -1}
          onClick={() => onChange(o.value)}
          className={cn(
            'h-8 min-w-11 rounded-lg px-2.5 text-[13px] font-medium press',
            mono && 'font-mono',
            o.value === value
              ? 'bg-foreground text-black'
              : 'text-muted-foreground enabled:hover:text-foreground disabled:text-idle',
          )}
        >
          {o.label}
        </button>
      ))}
    </div>
  )
}
