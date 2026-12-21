/** Waiting on something; its words go beside it. */
export function Spinner() {
  return (
    <svg aria-hidden viewBox="0 0 24 24" fill="none" strokeWidth="2.4" className="size-3.5 shrink-0 animate-turn">
      <circle cx="12" cy="12" r="9" className="stroke-line-control" />
      <circle cx="12" cy="12" r="9" strokeLinecap="round" strokeDasharray="14 43" className="stroke-muted-foreground" />
    </svg>
  )
}
