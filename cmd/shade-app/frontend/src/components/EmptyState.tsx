import type { ReactNode } from 'react'

/** What fills a screen that has nothing yet: a drawing, what the thing is, and how to get one. */
export function EmptyState({
  title,
  children,
  art = <Orbits />,
  actions,
}: {
  title: string
  children: ReactNode
  art?: ReactNode
  actions?: ReactNode
}) {
  return (
    <section
      aria-label={title}
      className="flex min-w-0 flex-1 animate-enter flex-col items-center justify-center gap-[18px] px-10 py-6 text-center"
    >
      {art}
      <div className="flex max-w-[360px] flex-col gap-1.5">
        <h1 className="text-xl leading-[26px] font-semibold tracking-[-0.02em]">{title}</h1>
        <p className="text-pretty text-muted-foreground">{children}</p>
      </div>
      {actions && <div className="flex gap-2">{actions}</div>}
    </section>
  )
}

function Orbits() {
  return (
    <svg aria-hidden viewBox="0 0 120 120" fill="none" className="size-[120px]">
      <circle cx="60" cy="60" r="58" className="stroke-line-faint" />
      <circle cx="60" cy="60" r="44" className="stroke-line" />
      <circle cx="60" cy="60" r="30" strokeWidth="1.5" className="stroke-input" />
      <path d="M60 30a30 30 0 0 1 0 60a17 30 0 0 0 0-60z" className="fill-line" />
      <circle cx="18" cy="74" r="4" className="fill-success" />
      <circle cx="98" cy="34" r="3" className="fill-idle" />
    </svg>
  )
}
