import type { ReactNode } from 'react'
import type { State } from '../api'
import type { Screen } from '../App'
import { Aurora, Avatar, BrandMark, cn, Dot, Grid } from './ui'

export type Section = 'home' | 'rooms' | 'settings'

const sections: { id: Section; label: string; screen: Screen }[] = [
  { id: 'home', label: 'Início', screen: { name: 'home' } },
  { id: 'rooms', label: 'Salas', screen: { name: 'rooms' } },
  { id: 'settings', label: 'Configurações', screen: { name: 'settings' } },
]

/** The frame of the signed-in screens: header with the tunnel's pill, the tabs, the page. */
export function Shell({
  state,
  section,
  go,
  children,
}: {
  state: State
  section: Section
  go: (s: Screen) => void
  children: ReactNode
}) {
  return (
    <div className="relative flex h-full flex-col overflow-hidden">
      <Grid />
      <Aurora className="-top-[260px] left-[62%]" />
      <header className="relative z-10 flex-none border-b border-border bg-black/60 backdrop-blur-md">
        <div className="flex h-14 items-center gap-3 px-7">
          <button type="button" onClick={() => go({ name: 'home' })} className="flex items-center gap-2.5 font-semibold">
            <BrandMark />
            Go VPN
          </button>
          <div className="flex-1" />
          <TunnelPill state={state} />
          <Avatar name={state.account.nickname} />
        </div>
        <nav aria-label="Seções" className="flex px-[18px]">
          {sections.map((s) => (
            <button
              key={s.id}
              type="button"
              onClick={() => go(s.screen)}
              aria-current={section === s.id ? 'page' : undefined}
              className={cn(
                'relative flex h-11 items-center px-2.5 transition-colors',
                section === s.id ? 'text-foreground' : 'text-muted-foreground hover:text-foreground',
              )}
            >
              {s.label}
              {section === s.id && <span className="absolute inset-x-2.5 bottom-0 h-0.5 rounded bg-foreground" />}
            </button>
          ))}
        </nav>
      </header>
      <main className="relative z-[1] min-h-0 flex-1 overflow-y-auto px-8 py-7">{children}</main>
    </div>
  )
}

function TunnelPill({ state }: { state: State }) {
  const d = state.discord
  let text = 'Discord fora do túnel'
  let tone: 'success' | 'warning' | 'muted' | 'destructive' = 'muted'
  if (state.network.state === 'no_service') {
    text = 'Serviço fora do ar'
    tone = 'destructive'
  } else if (d.healthy && d.tunneled) {
    text = d.rtt_ms ? `Discord no túnel · ${d.rtt_ms} ms` : 'Discord no túnel'
    tone = 'success'
  } else if (d.phase !== 'idle') {
    text = `Discord ${d.label}`
    tone = 'warning'
  }
  return (
    <span className="inline-flex h-7 items-center gap-2 rounded-full border border-border px-2.5 text-xs text-muted-foreground">
      <Dot tone={tone} live={tone === 'success'} />
      {text}
    </span>
  )
}
