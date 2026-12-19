import type { ReactNode } from 'react'
import { cn } from './ui'

/** The frame of the screens before signing in: a centered column, and the footer at the bottom. */
export function Centered({
  children,
  footer,
  className,
}: {
  children: ReactNode
  footer?: ReactNode
  className?: string
}) {
  return (
    <div className="flex h-full flex-col items-center overflow-y-auto p-6">
      <div className={cn('flex w-full flex-1 flex-col items-center justify-center gap-5', className)}>{children}</div>
      {footer}
    </div>
  )
}
