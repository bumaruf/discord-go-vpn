import { useEffect, useId, useLayoutEffect, useRef, useState, type ComponentPropsWithRef, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { cn } from './cn'
import { isTab } from './focus'

const gap = 6

// The focus a dialog gives back as it closes, by a press or by Esc, is no one asking for a tip.
let focusMayAsk = true
// Optional, because the captures load the boards outside a browser.
globalThis.addEventListener?.('keydown', (e) => (focusMayAsk = isTab(e)), true)
globalThis.addEventListener?.('pointerdown', () => (focusMayAsk = false), true)

type Target = { currentTarget: HTMLElement }

/**
 * The app's tooltip, for the element that takes on and holds tip. A native title stays drawn over
 * what a click opens, and past the window's edge, in WebKitGTK. cut: only while an ellipsis cuts
 * the element. help: at once, and through clicks.
 */
export function useTip(text: ReactNode, { cut = false, help = false } = {}) {
  const id = useId()
  const [at, setAt] = useState<DOMRect | null>(null)
  const pointed = useRef(false)
  const close = () => setAt(null)
  const open = ({ currentTarget: el }: Target) => {
    if (!cut || el.scrollWidth > el.clientWidth) setAt(el.getBoundingClientRect())
  }

  useEffect(() => {
    if (!at) return
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && close()
    window.addEventListener('scroll', close, true)
    window.addEventListener('keydown', onKey, true)
    return () => {
      window.removeEventListener('scroll', close, true)
      window.removeEventListener('keydown', onKey, true)
    }
  }, [at])

  const on = {
    // Not on enter, which also comes when the page puts the element under a pointer that is still.
    onPointerMove: (e: Target) => {
      if (!pointed.current) open(e)
      pointed.current = true
    },
    onPointerLeave: () => {
      pointed.current = false
      close()
    },
    onFocus: (e: Target) => focusMayAsk && open(e),
    onBlur: close,
    onClickCapture: help ? undefined : close,
  }
  return { on, id: at ? id : undefined, tip: at && createPortal(<Bubble id={id} at={at} delayed={!help}>{text}</Bubble>, document.body) }
}

function Bubble({ id, at, delayed, children }: { id: string; at: DOMRect; delayed: boolean; children: ReactNode }) {
  const width = document.documentElement.clientWidth
  const bubble = useRef<HTMLSpanElement>(null)
  useLayoutEffect(() => {
    const { offsetHeight: height, style } = bubble.current!
    const below = at.bottom + gap
    const top = below + height + gap <= window.innerHeight ? below : Math.max(gap, at.top - gap - height)
    style.top = `${top}px`
  })
  return (
    <span
      ref={bubble}
      role="tooltip"
      id={id}
      style={at.left + at.right < width ? { left: at.left } : { right: width - at.right }}
      className={cn(
        'pointer-events-none fixed z-50 w-max max-w-[250px] animate-fade rounded-[10px] border border-line-overlay bg-popover px-3 py-2 text-xs leading-4 text-pretty wrap-anywhere text-muted-foreground shadow-menu',
        delayed && '[animation-delay:500ms]',
      )}
    >
      {children}
    </span>
  )
}

/** Explains its children under the pointer or with the keyboard's focus, over any scrolling box. */
export function Tip({ text, className, children }: { text: string; className?: string; children: ReactNode }) {
  const { on, id, tip } = useTip(text, { help: true })
  return (
    <span tabIndex={0} aria-describedby={id} {...on} className={className}>
      {children}
      {tip}
    </span>
  )
}

/** One line of text, which the pointer shows whole when an ellipsis cuts it. */
export function CutText({ className, children, ...props }: ComponentPropsWithRef<'span'>) {
  const { on, tip } = useTip(children, { cut: true })
  return (
    <span className={cn('block truncate', className)} {...on} {...props}>
      {children}
      {tip}
    </span>
  )
}
