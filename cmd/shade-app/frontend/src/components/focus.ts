import { useLayoutEffect, useRef, useState, type RefObject } from 'react'

/** The control Tab must land on to stay among count of them, or null when the browser's own move does. */
export function wrapFocus(index: number, count: number, back: boolean): number | null {
  if (back) return index <= 0 ? count - 1 : null
  return index === -1 || index === count - 1 ? 0 : null
}

const focusable = 'a[href], button:enabled, input:enabled, select:enabled, textarea:enabled, [tabindex]'

function controls(panel: HTMLElement): HTMLElement[] {
  return [...panel.querySelectorAll<HTMLElement>(focusable)].filter((el) => el.tabIndex >= 0)
}

/**
 * Holds the keyboard inside an open dialog: Tab goes round its controls, Esc closes it, and closing
 * gives the focus back to what had it before. A control that handles Esc itself prevents the default.
 */
export function useDialogFocus(panel: RefObject<HTMLElement | null>, onClose: () => void) {
  // Read while rendering: by the effect, an autoFocus inside the dialog already took the focus.
  const [opener] = useState(() => document.activeElement)
  const first = useRef<HTMLElement | null>(null)
  const close = useRef(onClose)
  useLayoutEffect(() => {
    close.current = onClose
  })

  useLayoutEffect(() => {
    const el = panel.current
    if (!el) return
    if (el.contains(document.activeElement)) first.current = document.activeElement as HTMLElement
    else (first.current ?? el).focus()

    // On the document, because the focus falls to the body when the focused button goes away.
    const onKey = (e: KeyboardEvent) => {
      if (e.defaultPrevented) return
      if (e.key === 'Escape') {
        e.preventDefault()
        close.current()
      } else if (e.key === 'Tab') {
        const inside = controls(el)
        const next = wrapFocus(inside.indexOf(document.activeElement as HTMLElement), inside.length, e.shiftKey)
        if (next === null) return
        e.preventDefault()
        ;(inside[next] ?? el).focus()
      }
    }
    document.addEventListener('keydown', onKey)
    return () => {
      document.removeEventListener('keydown', onKey)
      if (opener instanceof HTMLElement) opener.focus()
    }
  }, [panel, opener])
}
