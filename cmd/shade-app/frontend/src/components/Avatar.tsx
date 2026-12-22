import { User } from 'lucide-react'
import type { ReactNode } from 'react'
import { cn } from './cn'

/** Someone's initial in a circle, or a figure while they have no name, beside it; children go over it. self is the account signed in here. */
export function Avatar({
  nickname,
  self,
  className = 'size-7 text-xs',
  children,
}: {
  nickname: string
  self?: boolean
  /** Its size and its text's. */
  className?: string
  children?: ReactNode
}) {
  return (
    <span
      aria-hidden
      className={cn(
        'relative flex flex-none items-center justify-center rounded-full font-semibold',
        self ? 'bg-foreground text-black' : 'border border-line-control bg-surface-hover',
        className,
      )}
    >
      {nickname.trim()[0]?.toUpperCase() ?? <User className="size-[55%]" />}
      {children}
    </span>
  )
}
