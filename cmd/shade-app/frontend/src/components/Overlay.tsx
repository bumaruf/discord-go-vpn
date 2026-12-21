import { useId, useRef, type FormEvent, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { useDialogFocus } from './focus'
import { cn } from './cn'

/** What Modal and Drawer share: the scrim under the app's bar, the dialog's role and its keyboard. */
export function Overlay({
  scrim,
  className,
  onClose,
  onSubmit,
  children,
}: {
  scrim: string
  className: string
  onClose: () => void
  onSubmit?: (e: FormEvent) => void
  children: (titleId: string) => ReactNode
}) {
  const titleId = useId()
  const panel = useRef<HTMLFormElement & HTMLDivElement>(null)
  useDialogFocus(panel, onClose)

  const Panel = onSubmit ? 'form' : 'div'
  // In the body, because a screen that is entering is transformed, and would hold a fixed child.
  return createPortal(
    <div
      className="fixed inset-0 z-50 flex pt-(--app-bar)"
      onMouseDown={(e) => {
        if (e.target !== e.currentTarget) return
        // Or the click would take the focus from the opener right after it got it back.
        e.preventDefault()
        onClose()
      }}
    >
      <div aria-hidden className={cn('pointer-events-none absolute inset-x-0 top-(--app-bar) bottom-0 animate-fade', scrim)} />
      <Panel
        ref={panel}
        role="dialog"
        aria-modal
        aria-labelledby={titleId}
        tabIndex={-1}
        noValidate={onSubmit ? true : undefined}
        onSubmit={onSubmit}
        className={cn('relative flex flex-col outline-none', className)}
      >
        {children(titleId)}
      </Panel>
    </div>,
    document.body,
  )
}
