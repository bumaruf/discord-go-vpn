import type { ReactNode } from 'react'
import type { Room, State } from '../api'
import type { Screen } from '../App'
import { onlineRoomCount, tunnelPill } from '../summary'
import { AccountMenu } from './AccountMenu'
import { Badge, BrandMark, cn, Dot } from './ui'

export type Section = 'home' | 'rooms' | 'transfers' | 'settings'

const sections: { id: Section; label: string; screen: Screen }[] = [
  { id: 'home', label: 'Início', screen: { name: 'home' } },
  { id: 'rooms', label: 'Salas', screen: { name: 'rooms' } },
  { id: 'transfers', label: 'Transferências', screen: { name: 'transfers' } },
  { id: 'settings', label: 'Configurações', screen: { name: 'settings' } },
]

/** The frame of the signed-in screens: header, tabs, the page. */
export function Shell({
  state,
  rooms,
  section,
  go,
  children,
}: {
  state: State
  rooms: Room[] | null
  section: Section
  go: (s: Screen) => void
  children: ReactNode
}) {
  const pill = tunnelPill(state)
  const online = onlineRoomCount(rooms, state.account.id)

  return (
    <div className="flex h-full flex-col">
      <header className="flex-none border-b border-border bg-background">
        <div className="mx-auto flex h-[52px] max-w-[960px] items-center gap-3 px-5">
          <button type="button" onClick={() => go({ name: 'home' })} className="flex items-center gap-2.5 font-medium">
            <BrandMark />
            Shade
          </button>
          <div className="ml-auto flex items-center gap-2">
            <span
              className={cn(
                'flex h-7 items-center gap-2 rounded-full border border-border px-2.5 text-xs',
                pill.tone === 'success' ? 'text-foreground' : 'text-muted-foreground',
              )}
            >
              <Dot tone={pill.tone} live={pill.live} />
              {pill.text}
            </span>
            <AccountMenu account={state.account} />
          </div>
        </div>
        <nav aria-label="Seções" className="mx-auto -mb-px flex h-10 max-w-[960px] px-3">
          {sections.map((s) => (
            <button
              key={s.id}
              type="button"
              onClick={() => go(s.screen)}
              aria-current={section === s.id ? 'page' : undefined}
              className={cn(
                'group relative flex items-center px-1 transition-colors',
                'after:absolute after:inset-x-2 after:bottom-0 after:h-0.5 after:rounded-full after:bg-foreground after:opacity-0',
                section === s.id ? 'text-foreground after:opacity-100' : 'text-muted-foreground hover:text-foreground',
              )}
            >
              <span className="flex items-center gap-2 rounded-md px-2 py-1.5 group-hover:bg-muted">
                {s.label}
                {s.id === 'rooms' && online > 0 && (
                  <Badge>
                    {online}
                    <span className="sr-only"> com gente online</span>
                  </Badge>
                )}
              </span>
            </button>
          ))}
        </nav>
      </header>
      <main className="min-h-0 flex-1 overflow-y-auto">
        <div className="mx-auto flex min-h-full max-w-[960px] flex-col gap-4 px-6 pt-4 pb-5">{children}</div>
      </main>
    </div>
  )
}
