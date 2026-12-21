import { Info, TriangleAlert } from 'lucide-react'
import type { ReactNode } from 'react'
import { cn } from './ui'

const tones = {
  danger: { box: 'border-danger-line bg-destructive/6', icon: <TriangleAlert className="text-danger" />, role: 'alert' },
  warning: { box: 'border-warning-line bg-warning/6', icon: <Info className="text-warning" />, role: 'note' },
}

/** Something about the whole screen: what happened, a line on it and, on the right, the one way out. */
export function Notice({
  tone,
  title,
  action,
  children,
}: {
  tone: keyof typeof tones
  title: ReactNode
  action?: ReactNode
  children?: ReactNode
}) {
  const look = tones[tone]
  return (
    <div
      role={look.role}
      className={cn(
        'flex shrink-0 animate-enter items-center gap-3 rounded-[14px] border py-2.5 pr-2.5 pl-4 [&>svg]:size-[18px] [&>svg]:shrink-0',
        look.box,
      )}
    >
      {look.icon}
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="font-medium">{title}</span>
        {children && <span className="text-[13px] leading-[18px] text-muted-foreground">{children}</span>}
      </div>
      {action}
    </div>
  )
}
