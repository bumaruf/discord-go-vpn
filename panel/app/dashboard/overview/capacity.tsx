import { volumeText } from '@/lib/format'
import { Meter } from '@/components/ui/meter'
import type { OverviewResponse } from '@/lib/overview'
import { MAX_ROOMS } from '@/lib/settings-limits'
import type { UsageFromDatabase } from '@/lib/usage'
import { formatDaysOfMonth, isNearLimit, percentOf } from './rules'

export function Capacity({
  waiting,
  connectedDevices,
  tunnels,
  month,
  quotaBytes,
  counts,
}: {
  /** No snapshot has arrived yet. */
  waiting: boolean
  connectedDevices: number
  tunnels: { used: number; limit: number }
  month: UsageFromDatabase
  quotaBytes: number | null
  counts: OverviewResponse | null
}) {
  const monthBytes = month ? month.totalRx + month.totalTx : 0

  return (
    <section
      aria-label="Capacidade do servidor"
      className="grid divide-y divide-hairline rounded-xl border bg-card sm:grid-cols-3 sm:divide-x sm:divide-y-0"
    >
      <Reading
        label="Túneis do Discord"
        value={waiting ? null : String(tunnels.used)}
        limit={tunnels.limit > 0 ? { ...tunnels, text: String(tunnels.limit) } : null}
        footer={waiting ? 'Esperando o servidor' : connectedPhrase(connectedDevices, tunnels.used)}
      />
      <Reading
        label="Tráfego do mês"
        value={month && volumeText(monthBytes)}
        limit={
          quotaBytes ? { used: monthBytes, limit: quotaBytes, text: volumeText(quotaBytes) } : null
        }
        footer={
          month ? formatDaysOfMonth(month.days[month.days.length - 1].day) : 'O banco não respondeu'
        }
      />
      <Reading
        label="Salas"
        value={counts && String(counts.rooms)}
        limit={{ used: counts?.rooms ?? 0, limit: MAX_ROOMS, text: String(MAX_ROOMS) }}
        footer={counts ? roomsPhrase(counts) : 'Sem resposta'}
      />
    </section>
  )
}

function connectedPhrase(connected: number, tunnels: number): string {
  if (connected === tunnels) return 'Dispositivos conectados agora'
  return connected === 1
    ? '1 dispositivo conectado agora'
    : `${connected} dispositivos conectados agora`
}

function roomsPhrase({ room_connections: devices, direct_paths: paths }: OverviewResponse): string {
  return [
    devices === 1 ? '1 dispositivo nas salas' : `${devices} dispositivos nas salas`,
    paths === 1 ? '1 caminho direto' : `${paths} caminhos diretos`,
  ].join(' · ')
}

function Reading({
  label,
  value,
  limit,
  footer,
}: {
  label: string
  /** `null` when it isn't known. */
  value: string | null
  limit: { used: number; limit: number; text: string } | null
  footer: string
}) {
  return (
    <div className="flex min-w-0 flex-col gap-2.5 p-4">
      <h2 className="text-[13px]/[18px] text-muted-foreground">{label}</h2>
      <p className="flex items-baseline gap-1.5 tabular-nums">
        <span className="text-[22px]/7 font-semibold tracking-tight">{value ?? '—'}</span>
        {value !== null && limit ? (
          <span className="text-sm text-muted-foreground">de {limit.text}</span>
        ) : null}
      </p>
      {value !== null && limit ? (
        <Meter
          label={`${label}: ${value} de ${limit.text}`}
          percent={percentOf(limit)}
          warning={isNearLimit(limit)}
        />
      ) : null}
      <p className="text-xs text-muted-foreground">{footer}</p>
    </div>
  )
}
