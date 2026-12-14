import type { ReactNode } from 'react'
import { Aurora, BrandMark, Grid } from './ui'

/** The frame of the screens before signing in. */
export function Centered({ children, footer }: { children: ReactNode; footer?: ReactNode }) {
  return (
    <div className="relative flex h-full flex-col items-center justify-center overflow-hidden px-6">
      <Grid />
      <Aurora className="-top-[300px] left-1/2 -translate-x-1/2" />
      <div className="relative flex w-full max-w-[400px] flex-col items-center gap-7 animate-gv-rise">
        <div className="flex items-center gap-2.5 font-semibold">
          <BrandMark />
          Go VPN
        </div>
        {children}
      </div>
      {footer && <div className="absolute bottom-6 text-xs text-muted-foreground">{footer}</div>}
    </div>
  )
}
