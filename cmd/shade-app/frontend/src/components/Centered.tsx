import type { ReactNode } from 'react'
import { cn } from './cn'
import { WindowBar } from './WindowFrame'

/** The frame of the screens before signing in: a column in the middle, its items entering in turn. */
export function Centered({ children, className }: { children: ReactNode; className?: string }) {
  return (
    <div className="relative flex h-full flex-col overflow-hidden">
      <div
        aria-hidden
        className="pointer-events-none absolute top-[-260px] left-1/2 h-[520px] w-[760px] -translate-x-1/2 rounded-full bg-[radial-gradient(closest-side,rgb(237_237_237/0.07),transparent)]"
      />
      <WindowBar />
      <div className="relative flex min-h-0 flex-1 flex-col items-center overflow-x-hidden overflow-y-auto px-6 py-4">
        <main className={cn('stagger my-auto flex w-full flex-col items-center', className)}>{children}</main>
      </div>
    </div>
  )
}
