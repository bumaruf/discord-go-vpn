import { StatusDot, type StatusTone } from '@/components/ui/status-dot'
import { cn } from '@/lib/utils'

/** The name's initial, with the state on its corner. The name itself is always written beside it. */
export function Avatar({
  name,
  tone,
  self = false,
  size = 'default',
}: {
  name: string
  tone?: StatusTone
  /** The admin who is looking. */
  self?: boolean
  size?: 'default' | 'lg'
}) {
  return (
    <span
      aria-hidden
      className={cn(
        'relative inline-flex shrink-0 items-center justify-center rounded-full border border-input bg-[#161616] font-semibold',
        self && 'border-foreground bg-foreground text-background',
        size === 'lg' ? 'size-[52px] text-xl' : 'size-7 text-xs',
      )}
    >
      {[...name][0]?.toUpperCase()}
      {tone ? (
        <StatusDot
          tone={tone}
          className={cn(
            'absolute rounded-full bg-card ring-2 ring-card',
            size === 'lg'
              ? 'right-0.5 bottom-0.5 size-2.5 *:size-2.5'
              : '-right-0.5 -bottom-0.5 size-1.5 *:size-1.5',
          )}
        />
      ) : null}
    </span>
  )
}
