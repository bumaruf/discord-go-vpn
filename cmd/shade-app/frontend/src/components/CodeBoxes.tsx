import { codeBoxes, codeLabel } from '../login'

/** A code to compare or read aloud, a digit per box. */
export function CodeBoxes({ code }: { code: string }) {
  return (
    <div role="img" aria-label={codeLabel(code)} className="flex gap-2">
      {codeBoxes(code).map((digit, i) => (
        <span
          key={i}
          aria-hidden
          className="flex h-15 w-13 items-center justify-center rounded-xl border border-line-control bg-card font-mono text-3xl font-medium shadow-raised"
        >
          {digit}
        </span>
      ))}
    </div>
  )
}
