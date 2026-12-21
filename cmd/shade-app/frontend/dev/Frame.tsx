import type { ReactNode } from 'react'

// [--board:1] styles nothing: bundle.test.ts looks for it, to tell that no class of dev/ shipped.
/** Lays out pieces that are not a whole screen. */
export function Frame({ children }: { children: ReactNode }) {
  return <div className="flex h-full flex-col gap-6 overflow-y-auto p-6 [--board:1]">{children}</div>
}

export function Row({ name, children }: { name: string; children: ReactNode }) {
  return (
    <section className="flex flex-col gap-2">
      <h2 className="text-xs text-muted-foreground">{name}</h2>
      <div className="flex flex-wrap items-center gap-4">{children}</div>
    </section>
  )
}
