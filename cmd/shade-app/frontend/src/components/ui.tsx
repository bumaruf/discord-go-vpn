import { cn } from './cn'
import { EclipseMark } from './Eclipse'

export function BrandMark({ className }: { className?: string }) {
  return (
    <span
      aria-hidden
      className={cn(
        'flex size-7 shrink-0 items-center justify-center rounded-md bg-foreground text-background [&_svg]:size-4',
        className,
      )}
    >
      <svg viewBox="2 2 20 20">
        <EclipseMark />
      </svg>
    </span>
  )
}
