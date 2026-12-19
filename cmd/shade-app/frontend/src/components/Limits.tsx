import { useId } from 'react'
import { cn } from './ui'

const limits = [2, 5, 8, 16, 32]
/** Creating with 0 leaves the limit to the server's default, set in the panel. */
export const serverDefaultLimit = 0

/** "Limite de pessoas": a row of choices, labelled apart because a label around buttons clicks the first. */
export function Limits({
  value,
  min = 0,
  offerServerDefault = false,
  onChange,
}: {
  value: number
  min?: number
  offerServerDefault?: boolean
  onChange: (n: number) => void
}) {
  const label = useId()
  return (
    <div className="flex flex-col gap-1.5">
      <span id={label} className="text-[13px] font-medium">
        Limite de pessoas
      </span>
      <div
        role="radiogroup"
        aria-labelledby={label}
        className="flex gap-1 self-start rounded-lg border border-input bg-background p-[3px]"
      >
        {(offerServerDefault ? [serverDefaultLimit, ...limits] : limits).map((n) => (
          <button
            key={n}
            type="button"
            role="radio"
            aria-checked={value === n}
            disabled={n < min}
            onClick={() => onChange(n)}
            className={cn(
              'h-7 min-w-9 rounded-md px-2 font-mono text-xs transition-colors disabled:opacity-30',
              value === n ? 'bg-foreground text-background' : 'text-muted-foreground hover:text-foreground',
            )}
          >
            {n === serverDefaultLimit ? 'Padrão' : n}
          </button>
        ))}
      </div>
    </div>
  )
}
