import { Activity, ArrowDown, ArrowUp, Power } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { api, errorText, type State } from '../api'
import { discordStats, discordStatus, type DiscordStat } from '../home'
import { Button, Card, cn, type Tone } from './ui'

const badgeTones: Record<Tone, string> = {
  success: 'bg-success/12 text-success',
  warning: 'bg-warning/12 text-warning',
  muted: 'bg-muted text-muted-foreground',
  download: 'bg-download/12 text-download',
  destructive: 'bg-destructive/12 text-destructive',
}

const statIcons: Record<DiscordStat['label'], ReactNode> = {
  RTT: <Activity className="text-muted-foreground" />,
  Download: <ArrowDown className="text-download" />,
  Upload: <ArrowUp className="text-upload" />,
}

/** The Discord tunnel: the v1 mode, still on its own. */
export function DiscordCard({ state }: { state: State }) {
  const [error, setError] = useState('')
  const idle = state.discord.phase === 'idle'
  const status = discordStatus(state, Date.now(), error)

  async function toggle() {
    setError('')
    try {
      await (idle ? api.discordConnect() : api.discordDisconnect())
    } catch (err) {
      setError(errorText(err))
    }
  }

  return (
    <section aria-label="Discord no túnel" className="flex-none">
      <Card className="flex flex-col gap-4 p-4">
        <div className="flex items-start justify-between gap-4">
          <div className="flex min-w-0 flex-col gap-1">
            <div className="flex items-center gap-2.5">
              <h2 className="text-base leading-5 font-medium">Discord no túnel</h2>
              <span
                className={cn(
                  'inline-flex h-5 items-center gap-1.5 rounded-full px-2 text-xs font-medium whitespace-nowrap',
                  badgeTones[status.tone],
                )}
              >
                <span className="size-1.5 rounded-full bg-current" />
                {status.text}
              </span>
            </div>
            <p
              role={status.failed ? 'alert' : undefined}
              title={status.failed ? status.description : undefined}
              className={status.failed ? 'line-clamp-2 text-destructive' : 'text-muted-foreground'}
            >
              {status.description}
            </p>
          </div>
          <Button
            onClick={toggle}
            disabled={state.network.state === 'no_service'}
            variant={idle ? 'default' : 'outline'}
          >
            <Power />
            {idle ? 'Conectar' : 'Desconectar'}
          </Button>
        </div>
        <div className="grid grid-cols-3 gap-3">
          {discordStats(state.discord).map((s) => (
            <div key={s.label} className="flex flex-col gap-1 rounded-lg border border-muted bg-background px-3 py-2">
              <span className="flex items-center justify-between text-xs leading-4 text-muted-foreground [&_svg]:size-3.5">
                {s.label}
                {statIcons[s.label]}
              </span>
              <span className="text-[22px] leading-6 font-semibold tracking-[-0.02em] tabular-nums">
                {s.value}
                {s.unit && (
                  <span className="ml-1 text-[13px] font-normal tracking-normal text-muted-foreground">{s.unit}</span>
                )}
              </span>
            </div>
          ))}
        </div>
      </Card>
    </section>
  )
}
