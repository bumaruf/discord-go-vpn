import { ArrowLeft } from 'lucide-react'
import type { ReactNode } from 'react'

/** The top of a screen: an optional way back, the title, a line under it and the screen's actions. */
export function PageHeader({
  title,
  description,
  back,
  actions,
}: {
  title: ReactNode
  description?: ReactNode
  back?: { label: string; onClick: () => void }
  actions?: ReactNode
}) {
  return (
    <div className="flex flex-none items-end justify-between gap-4">
      <div className="flex min-w-0 flex-col gap-1">
        {back && (
          <button
            type="button"
            onClick={back.onClick}
            className="inline-flex items-center gap-1 self-start text-[13px] leading-[18px] text-muted-foreground hover:text-foreground"
          >
            <ArrowLeft className="size-3.5" />
            {back.label}
          </button>
        )}
        <h1 className="truncate text-2xl leading-[30px] font-semibold tracking-[-0.02em]">{title}</h1>
        {description && <div className="text-muted-foreground">{description}</div>}
      </div>
      {actions && <div className="flex flex-none gap-2">{actions}</div>}
    </div>
  )
}
