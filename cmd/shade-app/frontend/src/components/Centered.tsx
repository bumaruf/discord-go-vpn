import type { ReactNode } from 'react'
import { BrandMark } from './ui'

/** The frame of the screens before signing in. */
export function Centered({ children, footer }: { children: ReactNode; footer?: ReactNode }) {
  return (
    <div className="flex h-full flex-col items-center overflow-y-auto px-6 py-6">
      <div className="flex w-full max-w-[360px] flex-1 flex-col items-center justify-center gap-5">
        <BrandMark className="size-10 rounded-[10px] [&_svg]:size-5" />
        {children}
      </div>
      {footer && <div className="pt-4 font-mono text-xs text-muted-foreground">{footer}</div>}
    </div>
  )
}
