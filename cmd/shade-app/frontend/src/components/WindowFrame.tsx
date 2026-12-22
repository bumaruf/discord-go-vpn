import { createContext, useContext, useEffect, useState, type ReactNode } from 'react'
import { api } from '../api'
import { cn } from './cn'

const FramelessContext = createContext(false)

/** Whether the page draws the window's own buttons: then the bars make room for them. */
export const useFrameless = () => useContext(FramelessContext)

/** Asks the Go side, which made the window, once for all the screens. */
export function FramelessProvider({ children }: { children: ReactNode }) {
  const [frameless, setFrameless] = useState(false)
  useEffect(() => {
    api.frameless().then(setFrameless)
  }, [])
  return <FramelessContext value={frameless}>{children}</FramelessContext>
}

/**
 * The window's buttons, and the area that drags it under everything else in the bar, which must be
 * a stacking context to hold it. Nothing where the system draws them.
 */
export function WindowControls({ className }: { className?: string }) {
  if (!useFrameless()) return null
  return (
    <>
      <div
        data-window-drag
        aria-hidden
        // A press here moves the window: the focus and an open dialog stay.
        onMouseDown={(e) => e.preventDefault()}
        className="absolute inset-0 -z-1"
      />
      <div role="group" aria-label="Janela" className={cn('flex self-stretch', className)}>
        <WindowButton label="Minimizar" icon="M0 5.5h10" onClick={api.minimiseWindow} className="hover:bg-white/9 active:bg-white/6" />
        <WindowButton
          label="Fechar"
          icon="M.5 .5l9 9M9.5 .5l-9 9"
          onClick={api.closeWindow}
          className="hover:bg-window-close hover:text-white active:bg-window-close/80"
        />
      </div>
    </>
  )
}

/** Out of the Tab order, as in every Windows app: the keyboard has Alt+Space and Alt+F4. */
function WindowButton({
  label,
  icon,
  onClick,
  className,
}: {
  label: string
  icon: string
  onClick: () => void
  className: string
}) {
  return (
    <button
      type="button"
      tabIndex={-1}
      aria-label={label}
      onMouseDown={(e) => e.preventDefault()}
      onClick={() => onClick()}
      className={cn('flex w-[46px] items-center justify-center transition-colors duration-100', className)}
    >
      <svg aria-hidden viewBox="0 0 10 10" className="size-2.5" fill="none" stroke="currentColor">
        <path d={icon} />
      </svg>
    </button>
  )
}

/** The bar of the screens without the app's bar: only the window's buttons. */
export function WindowBar() {
  if (!useFrameless()) return null
  return (
    <div className="relative z-10 flex h-8 flex-none justify-end">
      <WindowControls />
    </div>
  )
}
