import { useEffect, useLayoutEffect, useRef, useState, type RefObject } from 'react'

/** The control Tab must land on to stay among count of them, or null when the browser's own move does. */
export function wrapFocus(index: number, count: number, back: boolean): number | null {
  if (back) return index <= 0 ? count - 1 : null
  return index === -1 || index === count - 1 ? 0 : null
}

/** WebKitGTK names Shift+Tab only by its code. */
export const isTab = (e: { key: string; code: string }) => e.key === 'Tab' || e.code === 'Tab'

const focusable = 'a[href], button:enabled, input:enabled, select:enabled, textarea:enabled, [tabindex]'

function controls(panel: HTMLElement): HTMLElement[] {
  return [...panel.querySelectorAll<HTMLElement>(focusable)].filter((el) => el.tabIndex >= 0)
}

// The open dialogs, the one on top last: a link can open one over another.
const openDialogs: HTMLElement[] = []
const openers = new WeakMap<Element, Element | null>()

/** What to give the focus back to: the opener or, when it went away with its own dialog, that dialog's. */
function standingOpener(opener: Element | null): Element | null {
  if (!opener || opener.isConnected) return opener
  const dialog = opener.closest('[role="dialog"]')
  return dialog && standingOpener(openers.get(dialog) ?? null)
}

/**
 * Holds the keyboard inside the dialog on top: Tab goes round its controls, Esc or a press outside
 * closes it, and closing gives the focus back to what had it before. A control that handles Esc
 * itself prevents the default.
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
    openDialogs.push(el)
    openers.set(el, opener)
    if (el.contains(document.activeElement)) first.current = document.activeElement as HTMLElement
    else (first.current ?? el).focus()

    const onTop = () => openDialogs.at(-1) === el

    // On the document, because the focus falls to the body when the focused button goes away.
    const onKey = (e: KeyboardEvent) => {
      if (e.defaultPrevented || !onTop()) return
      if (e.key === 'Escape') {
        e.preventDefault()
        close.current()
      } else if (isTab(e)) {
        const inside = controls(el)
        const next = wrapFocus(inside.indexOf(document.activeElement as HTMLElement), inside.length, e.shiftKey)
        if (next === null) return
        e.preventDefault()
        ;(inside[next] ?? el).focus()
      }
    }

    // On the document too, for the app's bar, which no scrim covers: the press closes the dialog
    // and its click still does what the bar's button does.
    const onPress = (e: MouseEvent) => {
      const target = e.target as Node
      if (e.defaultPrevented || !onTop() || el.contains(target)) return
      // Or a click on the scrim would take the focus from the opener right after it got it back.
      if (el.parentElement?.contains(target)) e.preventDefault()
      close.current()
    }
    document.addEventListener('keydown', onKey)
    document.addEventListener('mousedown', onPress)
    return () => {
      document.removeEventListener('keydown', onKey)
      document.removeEventListener('mousedown', onPress)
      openDialogs.splice(openDialogs.indexOf(el), 1)
      const back = standingOpener(opener)
      if (back instanceof HTMLElement) back.focus()
    }
  }, [panel, opener])
}

/**
 * Keeps Tab going round the window while no dialog holds it: past the last control, WebKitGTK gives
 * the keyboard to the window around the page, which never gives it back.
 */
export function useWindowFocus() {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (!isTab(e) || e.defaultPrevented || openDialogs.length > 0) return
      const all = controls(document.body)
      const active = document.activeElement ?? document.body
      const ahead = e.shiftKey ? Node.DOCUMENT_POSITION_PRECEDING : Node.DOCUMENT_POSITION_FOLLOWING
      if (active !== document.body && all.some((el) => active.compareDocumentPosition(el) & ahead)) return
      e.preventDefault()
      all.at(e.shiftKey ? -1 : 0)?.focus()
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [])
}
