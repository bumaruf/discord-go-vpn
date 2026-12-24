import { Info, TriangleAlert } from 'lucide-react'
import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

/** What is wrong, in a sentence, and the one thing to do about it. */
export function Notice({
  tone,
  title,
  children,
  action,
}: {
  tone: 'warning' | 'error'
  title: string
  children?: ReactNode
  action?: ReactNode
}) {
  const Icon = tone === 'error' ? TriangleAlert : Info
  return (
    <div
      role={tone === 'error' ? 'alert' : 'note'}
      className={cn(
        'flex flex-wrap items-center gap-3 rounded-xl border py-2.5 pr-2.5 pl-4',
        tone === 'error'
          ? 'border-danger-line bg-destructive/6'
          : 'border-warning-line bg-warning/6',
      )}
    >
      <Icon
        className={cn('size-[18px] shrink-0', tone === 'error' ? 'text-danger' : 'text-warning')}
        aria-hidden
      />
      <div className="flex min-w-0 flex-[1_1_260px] flex-col gap-0.5">
        <p className="text-sm font-medium">{title}</p>
        {children ? <div className="text-[13px] text-muted-foreground">{children}</div> : null}
      </div>
      {action}
    </div>
  )
}
