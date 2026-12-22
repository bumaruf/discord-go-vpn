import type { ReactNode } from 'react'
import type { Room, State } from '../api'
import type { Screen } from '../App'
import type { Section } from '../screen'
import { onlineRoomCount, onlineRoomsLabel } from '../summary'
import { AccountMenu } from './AccountMenu'
import { BrandMark } from './BrandMark'
import { cn } from './cn'
import { segmentTab, segmentTrack } from './segments'
import { useFrameless, WindowControls } from './WindowFrame'

const tabs: { section: Section; label: string }[] = [
  { section: 'home', label: 'Início' },
  { section: 'rooms', label: 'Salas' },
  { section: 'transfers', label: 'Arquivos' },
]

/** The frame of the signed-in screens: the app's bar and, under it, the screen, which scrolls; the rooms scroll inside. */
export function Shell({
  state,
  rooms,
  section,
  go,
  children,
}: {
  state: State
  rooms: Room[] | null
  section: Section | null
  go: (s: Screen) => void
  children: ReactNode
}) {
  const frameless = useFrameless()
  const online = onlineRoomCount(rooms, state.account.id)

  return (
    <div className="flex h-full flex-col">
      <header
        className={cn(
          'relative z-20 flex h-(--app-bar) flex-none items-center gap-3 border-b border-line-faint bg-background pl-3',
          !frameless && 'pr-2.5',
        )}
      >
        <button
          type="button"
          onClick={() => go({ name: 'home' })}
          className="flex h-9 items-center gap-2.5 rounded-[9px] px-2 font-semibold tracking-[-0.01em] press hover:bg-surface-hover"
        >
          <BrandMark />
          Shade
        </button>
        <nav aria-label="Seções" className={segmentTrack}>
          {tabs.map((t) => (
            <button
              key={t.section}
              type="button"
              onClick={() => go({ name: t.section })}
              aria-current={section === t.section ? 'page' : undefined}
              className={cn(
                'flex h-[30px] items-center gap-[7px] rounded-lg px-3 text-[13px] font-medium press',
                segmentTab(section === t.section),
              )}
            >
              {t.label}
              {t.section === 'rooms' && online > 0 && (
                <>
                  <span
                    aria-hidden
                    className="h-[18px] min-w-[18px] rounded-full bg-success/14 px-[5px] text-center text-[11px] leading-[18px] font-semibold text-success tabular-nums"
                  >
                    {online}
                  </span>
                  <span className="sr-only">, {onlineRoomsLabel(online)}</span>
                </>
              )}
            </button>
          ))}
        </nav>
        <AccountMenu state={state} go={go} />
        {/* Over the bar's bottom line, or the icons would fall on half a pixel. */}
        <WindowControls className="-mb-px" />
      </header>
      {section === 'rooms' ? (
        <main className="min-h-0 flex-1">{children}</main>
      ) : (
        <main className="min-h-0 flex-1 overflow-y-auto">
          <div className="mx-auto flex min-h-full max-w-[960px] flex-col gap-4 px-6 pt-4 pb-5">{children}</div>
        </main>
      )}
    </div>
  )
}
