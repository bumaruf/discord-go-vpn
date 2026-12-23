import { X } from 'lucide-react'
import type { ReactNode } from 'react'
import { IconButton } from './Button'
import { Overlay } from './Overlay'
import { CutText } from './Tip'

/** A panel on the right edge, for what is done to the thing on screen. Its body scrolls; footer stays. */
export function Drawer({
  title,
  footer,
  onClose,
  children,
}: {
  title: ReactNode
  footer?: ReactNode
  onClose: () => void
  children: ReactNode
}) {
  return (
    <Overlay
      drawer
      scrim="bg-black/60"
      onClose={onClose}
      className="ml-auto h-full w-(--drawer) animate-drawer border-l border-line-overlay bg-surface-overlay shadow-drawer"
    >
      {(titleId) => (
        <>
          <div className="flex h-14 flex-none items-center justify-between gap-3 border-b border-line-faint pr-3 pl-5">
            <h2 id={titleId} className="min-w-0 text-base leading-[22px] font-semibold tracking-[-0.01em]">
              <CutText>{title}</CutText>
            </h2>
            <IconButton label="Fechar" onClick={onClose}>
              <X />
            </IconButton>
          </div>
          <div className="flex min-h-0 flex-1 flex-col gap-3.5 overflow-y-auto px-5 py-3.5">{children}</div>
          {footer && <div className="flex-none border-t border-line-faint px-5 pt-3 pb-4">{footer}</div>}
        </>
      )}
    </Overlay>
  )
}
