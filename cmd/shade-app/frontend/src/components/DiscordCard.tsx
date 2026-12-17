import { Power, PowerOff } from 'lucide-react'
import { useState } from 'react'
import { api, errorText, type State } from '../api'
import { formatRate, since } from '../format'
import { discordLabel, tunnelPill } from '../summary'
import { Aurora, Button, Dot, ErrorText } from './ui'

/** The Discord tunnel: the v1 mode, still on its own. */
export function DiscordCard({ state }: { state: State }) {
  const d = state.discord
  const [error, setError] = useState('')
  const noService = state.network.state === 'no_service'
  const idle = d.phase === 'idle'
  const up = d.healthy && d.tunneled
  const pill = tunnelPill(state)

  async function toggle() {
    setError('')
    try {
      await (idle ? api.discordConnect() : api.discordDisconnect())
    } catch (err) {
      setError(errorText(err))
    }
  }

  let status = idle ? 'Desligado' : discordLabel(d)
  if (up) status = `Conectado ${since(d.since)}`
  if (noService) status = 'Serviço fora do ar'

  return (
    <section aria-label="Modo Discord" className="relative flex-none overflow-hidden rounded-2xl bg-border p-px animate-gv-rise">
      {up && (
        <div
          aria-hidden
          className="absolute left-1/2 top-1/2 -ml-[550px] -mt-[550px] size-[1100px] animate-gv-spin bg-[conic-gradient(from_0deg,transparent_0deg,transparent_280deg,#52A8FF_330deg,#FFFFFF_350deg,transparent_360deg)]"
        />
      )}
      <div className="relative flex items-center gap-9 overflow-hidden rounded-[15px] bg-card px-[26px] py-[22px]">
        <Aurora className="-left-20 -top-[120px] size-[320px] opacity-[0.18]" />
        <div className="relative flex w-[230px] flex-none flex-col gap-1.5">
          <span className={up ? 'inline-flex items-center gap-2 text-[13px] text-success' : 'inline-flex items-center gap-2 text-[13px] text-muted-foreground'}>
            <Dot tone={pill.tone} live={pill.live} />
            {status}
          </span>
          <span className="text-xl font-semibold tracking-tight">Discord no túnel</span>
          <span className="text-[13px] text-muted-foreground">
            {d.progress && !up ? d.progress : 'Só o Discord sai pela VPN. O resto do PC segue na rede normal.'}
          </span>
        </div>
        <div className="relative flex gap-7">
          <Stat label="RTT" value={up && d.rtt_ms ? `${d.rtt_ms} ms` : '—'} />
          {d.metered && (
            <>
              <Stat label="Download" value={up ? formatRate(d.down) : '—'} className="text-download" />
              <Stat label="Upload" value={up ? formatRate(d.up) : '—'} className="text-upload" />
            </>
          )}
        </div>
        <Bars on={up} />
        <div className="relative flex flex-col items-end gap-2">
          <Button onClick={toggle} disabled={noService} variant={idle ? 'primary' : 'secondary'}>
            {idle ? <Power /> : <PowerOff />}
            {idle ? 'Conectar' : 'Desconectar'}
          </Button>
          <ErrorText>{error || d.error}</ErrorText>
        </div>
      </div>
    </section>
  )
}

function Stat({ label, value, className }: { label: string; value: string; className?: string }) {
  return (
    <div className="flex flex-col gap-0.5">
      <span className="text-xs text-muted-foreground">{label}</span>
      <span className={`font-mono text-lg font-medium ${className ?? ''}`}>{value}</span>
    </div>
  )
}

const bars = [18, 26, 14, 30, 22, 36, 20, 28, 40, 24, 32, 44, 26, 38]

function Bars({ on }: { on: boolean }) {
  return (
    <div aria-hidden className="relative flex h-[52px] flex-1 items-end justify-end gap-[3px]">
      {bars.map((h, i) => (
        <span
          key={i}
          className={on ? 'w-1 rounded-sm bg-download animate-gv-bar' : 'w-1 rounded-sm bg-border'}
          style={{ height: h, opacity: on ? 0.35 + i * 0.03 : 1, animationDelay: `${((bars.length - i) * 0.13) % 1.6}s` }}
        />
      ))}
    </div>
  )
}
