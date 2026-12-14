import { cn } from '@/lib/utils'

/** The Eclipse mark (brand/shade): a ring with its right half shaded. */
function Eclipse() {
  return (
    <svg viewBox="2 2 20 20">
      <circle cx="12" cy="12" r="8" fill="none" stroke="currentColor" strokeWidth="1.8" />
      <path d="M12 4a8 8 0 0 1 0 16a4.5 8 0 0 0 0-16z" fill="currentColor" />
    </svg>
  )
}

export function BrandMark({ className }: { className?: string }) {
  return (
    <span
      className={cn(
        'flex size-7 shrink-0 items-center justify-center rounded-md bg-foreground text-background [&_svg]:size-4',
        className,
      )}
      aria-hidden
    >
      <Eclipse />
    </span>
  )
}
