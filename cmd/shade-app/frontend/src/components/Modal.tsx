import { X } from 'lucide-react'
import type { FormEvent, ReactNode } from 'react'
import { IconButton } from './Button'
import { Overlay } from './Overlay'
import { cn } from './ui'

const sizes = {
  sm: { panel: 'w-[432px] gap-4 px-6 pt-[22px] pb-5', title: 'text-lg leading-6', description: 'text-[13px] leading-[18px]' },
  lg: { panel: 'w-[600px] gap-5 p-6', title: 'text-xl leading-[26px]', description: '' },
}

/**
 * A window over the screen. Rendering it opens it; Esc, the X and a click outside call onClose.
 * With onSubmit, the whole window is the form. actions go on the right of its foot.
 */
export function Modal({
  title,
  description,
  size = 'sm',
  actions,
  onClose,
  onSubmit,
  children,
}: {
  title: ReactNode
  description?: ReactNode
  size?: keyof typeof sizes
  actions?: ReactNode
  onClose: () => void
  onSubmit?: (e: FormEvent) => void
  children?: ReactNode
}) {
  const look = sizes[size]
  return (
    <Overlay
      scrim="bg-black/72"
      onClose={onClose}
      onSubmit={onSubmit}
      className={cn(
        'm-auto max-h-full animate-sheet overflow-y-auto rounded-[20px] border border-line-overlay bg-surface-overlay shadow-overlay',
        look.panel,
      )}
    >
      {(titleId) => (
        <>
          <div className="flex flex-col gap-1 pr-9">
            <h2 id={titleId} className={cn('font-semibold tracking-[-0.02em]', look.title)}>
              {title}
            </h2>
            {description && <p className={cn('text-pretty text-muted-foreground', look.description)}>{description}</p>}
          </div>
          {children}
          {actions && <div className="flex justify-end gap-2">{actions}</div>}
          {/* Last, so Tab reaches what the window is about first. */}
          <IconButton label="Fechar" onClick={onClose} className="absolute top-3 right-3">
            <X />
          </IconButton>
        </>
      )}
    </Overlay>
  )
}
