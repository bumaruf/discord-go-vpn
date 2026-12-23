import { RotateCw } from 'lucide-react'
import { useRef } from 'react'
import type { State } from '../api'
import { tunnelMeasures, tunnelSwitch, type TunnelStatus } from '../home'
import { serviceDown } from '../rooms'
import { Button } from './Button'
import { cn } from './cn'
import { Eclipse } from './Eclipse'
import { Measure } from './Measure'
import { Switch, type SwitchState } from './Switch'

const looks: Record<SwitchState, string> = {
  off: 'border-line shadow-raised',
  connecting: 'border-line shadow-raised',
  on: 'border-success/28 shadow-live',
  error: 'border-danger-line shadow-raised',
}

/** Discord's tunnel: the eclipse, its state in words, its readings and its switch. */
export function DiscordCard({ state, tunnel, turn }: { state: State; tunnel: TunnelStatus; turn: (on: boolean) => void }) {
  const card = useRef<HTMLElement>(null)
  const look = tunnelSwitch[tunnel.kind]
  const locked = serviceDown(state)

  function retry() {
    // The button leaves with the error, and would take the focus along.
    card.current?.querySelector<HTMLElement>('[role="switch"]')?.focus()
    turn(true)
  }

  return (
    <section
      ref={card}
      aria-labelledby="discord-title"
      className={cn(
        'relative flex min-h-[108px] shrink-0 items-center gap-4 rounded-2xl border bg-card py-1.5 pr-3 pl-[18px] transition-[border-color,box-shadow,opacity] duration-320 ease-out-soft',
        looks[look],
        // Dimmed, what to do about a Discord without internet would be hard to read.
        locked && !state.discord.left_in_tunnel && 'locked',
      )}
    >
      {/* Its own layer, since a gradient doesn't fade in. */}
      <span
        aria-hidden
        className={cn(
          'pointer-events-none absolute inset-0 rounded-[inherit] bg-[radial-gradient(ellipse_at_10%_50%,rgb(69_212_131/0.1),transparent_60%)] transition-opacity duration-400 ease-out-soft',
          look !== 'on' && 'opacity-0',
        )}
      />
      <Eclipse state={look} />
      <div className="relative flex min-w-0 flex-1 flex-col gap-[3px]">
        <h2 id="discord-title" className="text-base leading-[22px] font-semibold tracking-[-0.01em]">
          Discord no túnel
        </h2>
        <p
          id="discord-status"
          role={tunnel.failed ? 'alert' : undefined}
          title={tunnel.line}
          className={cn(
            'text-[13px] wrap-anywhere leading-[18px] text-pretty transition-colors duration-240',
            tunnel.failed ? 'text-danger' : 'text-muted-foreground',
          )}
        >
          {tunnel.line}
        </p>
      </div>
      {look === 'on' && (
        <div
          role="group"
          aria-label="Medidas do túnel"
          // The room all three take, so the text beside it doesn't wrap again as they come and change.
          className="relative flex min-w-[308px] shrink-0 justify-end gap-1.5 stagger"
        >
          {tunnelMeasures(state.discord).map((m) => (
            <Measure key={m.kind} {...m} />
          ))}
        </div>
      )}
      {look === 'error' && (
        <Button size="sm" onClick={retry} className="relative animate-enter">
          <RotateCw />
          Tentar de novo
        </Button>
      )}
      <div className="relative flex">
        <Switch
          label="Discord no túnel"
          describedBy="discord-status"
          state={look}
          disabled={locked}
          onChange={turn}
        />
      </div>
    </section>
  )
}
