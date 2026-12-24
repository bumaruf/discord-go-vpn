'use client'

import { useEffect, useEffectEvent, useRef, type ReactNode } from 'react'
import { Button } from '@/components/ui/button'

/** Asks where the action is, saying what it takes down. The buttons wrap below in a narrow place. */
export function InlineConfirm({
  title,
  children,
  confirmLabel,
  pending = false,
  onConfirm,
  onCancel,
}: {
  title: string
  children: ReactNode
  confirmLabel: string
  pending?: boolean
  onConfirm: () => void
  onCancel: () => void
}) {
  const box = useRef<HTMLDivElement>(null)
  const cancel = useEffectEvent(onCancel)
  useEffect(() => {
    function onKeyDown(event: KeyboardEvent) {
      if (event.key !== 'Escape' || isBehindDialog(box.current)) return
      event.stopPropagation()
      cancel()
    }
    // On the window, which hears the key before the document, where the drawer around it listens
    // to close itself.
    window.addEventListener('keydown', onKeyDown, { capture: true })
    return () => window.removeEventListener('keydown', onKeyDown, { capture: true })
  }, [])

  return (
    <div
      ref={box}
      role="alertdialog"
      aria-label={title}
      className="flex flex-wrap items-center gap-x-4 gap-y-3 rounded-xl border border-danger-line bg-destructive/6 py-3 pr-3 pl-4"
    >
      <div className="flex min-w-0 flex-[1_1_260px] flex-col gap-1">
        <p className="text-sm font-medium">{title}</p>
        <div className="text-[13px] text-muted-foreground">{children}</div>
      </div>
      <div className="ml-auto flex items-center gap-2">
        <Button variant="ghost" autoFocus disabled={pending} onClick={onCancel}>
          Cancelar
        </Button>
        <Button variant="danger" disabled={pending} onClick={onConfirm}>
          {confirmLabel}
        </Button>
      </div>
    </div>
  )
}

/** Such as the search, opened over the page by its shortcut: the key is that dialog's. */
function isBehindDialog(box: Element | null): boolean {
  const dialogs = document.querySelectorAll('[role=dialog][data-state=open]')
  return [...dialogs].some((dialog) => !dialog.contains(box))
}
