import type { ReactNode } from 'react'
import { Section } from '@/components/ui/section'

export function SettingList({
  title,
  aside,
  children,
}: {
  title: string
  aside?: ReactNode
  children: ReactNode
}) {
  return (
    <Section title={title} aside={aside}>
      <div className="divide-y divide-hairline rounded-xl border bg-card">{children}</div>
    </Section>
  )
}

export function SettingRow({
  title,
  help,
  children,
}: {
  title: ReactNode
  help: ReactNode
  children: ReactNode
}) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2.5 px-4 py-3">
      <div className="flex min-w-0 flex-[1_1_200px] flex-col">
        <span className="text-sm font-medium">{title}</span>
        <span className="text-[13px] text-muted-foreground">{help}</span>
      </div>
      {children}
    </div>
  )
}
