import type { ReactNode } from 'react'
import { BrandMark } from './ui'

/** The frame of the screens before signing in. */
export function Centered({ children, footer }: { children: ReactNode; footer?: ReactNode }) {
  return (
    <div className="relative flex h-full flex-col items-center justify-center overflow-hidden px-6">
      <div className="flex w-full max-w-[400px] flex-col items-center gap-7">
        <div className="flex items-center gap-2.5 font-semibold">
          <BrandMark />
          Shade
        </div>
        {children}
      </div>
      {footer && <div className="absolute bottom-6 text-xs text-muted-foreground">{footer}</div>}
    </div>
  )
}
