'use client'

import { useRef } from 'react'

interface FocusHandlers {
  onOpenAutoFocus?: (event: Event) => void
  onCloseAutoFocus?: (event: Event) => void
}

/**
 * Gives the focus back to what had it when a dialog opened. Radix only knows the dialog's own
 * trigger, and one opened by the URL or by a menu has none, so closing it would drop the focus.
 */
export function useReturnFocus({
  onOpenAutoFocus,
  onCloseAutoFocus,
}: FocusHandlers): FocusHandlers {
  const opener = useRef<Element | null>(null)

  return {
    onOpenAutoFocus(event) {
      opener.current = document.activeElement
      onOpenAutoFocus?.(event)
    },
    onCloseAutoFocus(event) {
      onCloseAutoFocus?.(event)
      const element = opener.current
      if (event.defaultPrevented || !(element instanceof HTMLElement)) return
      if (!element.isConnected || element === document.body) return
      event.preventDefault()
      element.focus()
    },
  }
}
