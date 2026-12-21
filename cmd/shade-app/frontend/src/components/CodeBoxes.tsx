import { codeBoxes, codeLabel } from '../login'
import { cn } from './cn'

/** A code to compare or read aloud, a digit per box. onCard is for a card, whose color is the boxes' own. */
export function CodeBoxes({ code, onCard }: { code: string; onCard?: boolean }) {
  return (
    <div role="img" aria-label={codeLabel(code)} className="flex gap-2">
      {codeBoxes(code).map((digit, i) => (
        <span
          key={i}
          aria-hidden
          className={cn(
            'flex h-15 w-13 items-center justify-center rounded-xl border border-line-control font-mono text-3xl font-medium shadow-raised',
            onCard ? 'bg-black' : 'bg-card',
          )}
        >
          {digit}
        </span>
      ))}
    </div>
  )
}
