import { useEffect, useId, useState, type ReactNode } from 'react'
import { createPortal } from 'react-dom'

const gap = 6
/** The room a tip of three lines needs below what it explains, before it goes above. */
const roomBelow = 84

/** Explains its children under the pointer or with the keyboard's focus, over any scrolling box. */
export function Tip({ text, className, children }: { text: string; className?: string; children: ReactNode }) {
  const id = useId()
  const [at, setAt] = useState<DOMRect | null>(null)
  const open = (e: { currentTarget: HTMLElement }) => setAt(e.currentTarget.getBoundingClientRect())
  const close = () => setAt(null)

  useEffect(() => {
    if (!at) return
    window.addEventListener('scroll', close, true)
    return () => window.removeEventListener('scroll', close, true)
  }, [at])

  const above = at && window.innerHeight - at.bottom < roomBelow
  return (
    <span
      tabIndex={0}
      aria-describedby={at ? id : undefined}
      onPointerEnter={open}
      onPointerLeave={close}
      onFocus={open}
      onBlur={close}
      className={className}
    >
      {children}
      {at &&
        createPortal(
          <span
            role="tooltip"
            id={id}
            style={{
              right: document.documentElement.clientWidth - at.right,
              ...(above ? { bottom: window.innerHeight - at.top + gap } : { top: at.bottom + gap }),
            }}
            className="pointer-events-none fixed z-50 w-[250px] animate-fade rounded-[10px] border border-line-overlay bg-popover px-3 py-2 text-xs leading-4 text-pretty text-muted-foreground shadow-menu"
          >
            {text}
          </span>,
          document.body,
        )}
    </span>
  )
}
