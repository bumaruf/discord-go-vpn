'use client'

import {
  ArrowDown,
  ArrowUp,
  DoorOpen,
  HardDrive,
  MonitorSmartphone,
  Route,
  UserRound,
  Waypoints,
  type LucideIcon,
} from 'lucide-react'
import Link from 'next/link'
import { Suspense, type ReactNode } from 'react'
import { ChartNotice, DailyBars, NoUsageNotice, UsageTotals } from '@/components/charts/daily-bars'
import { Throughput } from '@/components/charts/throughput'
import { TrafficLegend } from '@/components/charts/traffic-series'
import { useLiveState } from '@/components/live-provider'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Progress } from '@/components/ui/progress'
import type { OverviewResponse } from '@/lib/overview'
import type { UsageFromDatabase } from '@/lib/usage'
import { usagePeriodPhrase, type UsagePeriod } from '@/lib/usage-period'
import { formatRate, formatVolume } from '@/lib/format'
import { cn } from '@/lib/utils'
import { useRegistry } from './registry-provider'
import { ROUTES, V1_ROUTES } from './routes'
import { v1Usage } from './v1/v1-usage'

const GB = 1024 ** 3

export function Overview({
  period,
  usage,
  month,
  quotaGb,
  counts,
}: {
  period: UsagePeriod
  usage: UsageFromDatabase
  month: UsageFromDatabase
  quotaGb: number | null
  counts: OverviewResponse | null
}) {
  const { snapshot, history: liveHistory, source } = useLiveState()

  const isLive = source === 'live'
  const down = formatRate(snapshot.down_bps)
  const up = formatRate(snapshot.up_bps)

  const phrase = usagePeriodPhrase(period)
  const total = usage ? usage.totalRx + usage.totalTx : 0
  const volume = formatVolume(total)

  return (
    <>
      <RoomKpis counts={counts} />
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <Kpi
          label="Dispositivos conectados"
          icon={MonitorSmartphone}
          value={`${snapshot.online}`}
          unit={`de ${snapshot.active}`}
          footer={
            <>
              {snapshot.limit > 0
                ? `Agora, com limite de ${snapshot.limit} simultâneos`
                : 'Agora; limite não informado pelo servidor'}
              <Suspense fallback={null}>
                <V1Share />
              </Suspense>
            </>
          }
        />
        <Kpi
          label="Download agora"
          icon={ArrowDown}
          iconClassName="text-download"
          value={isLive ? down.value : '—'}
          unit={isLive ? down.unit : undefined}
          footer={isLive ? 'Amostra do último segundo' : 'Sem conexão ao vivo'}
        />
        <Kpi
          label="Upload agora"
          icon={ArrowUp}
          iconClassName="text-upload"
          value={isLive ? up.value : '—'}
          unit={isLive ? up.unit : undefined}
          footer={isLive ? 'Amostra do último segundo' : 'Sem conexão ao vivo'}
        />
        <Kpi
          label="Consumo"
          icon={HardDrive}
          value={usage ? volume.value : '—'}
          unit={usage ? volume.unit : undefined}
          footer={usage ? capitalize(phrase) : 'O banco não respondeu'}
        />
      </div>

      {quotaGb ? <MonthlyQuota month={month} quotaGb={quotaGb} /> : null}

      <Card>
        <ChartHeader
          title="Utilização"
          description="Todos os dispositivos somados, ao vivo no último minuto"
          aside={isLive ? <TrafficLegend /> : null}
        />
        <CardContent>
          {isLive ? (
            <Throughput history={liveHistory} />
          ) : (
            <ChartNotice message="O gráfico ao vivo volta quando o painel reconectar ao servidor." />
          )}
        </CardContent>
      </Card>

      <Card>
        <ChartHeader
          title="Consumo diário"
          description={`Todos os dispositivos, ${phrase}`}
          aside={usage && total > 0 ? <UsageTotals summary={usage} /> : null}
        />
        <CardContent>
          {usage === null ? (
            <ChartNotice message="O banco não respondeu, então o histórico está indisponível." />
          ) : total > 0 ? (
            <DailyBars summary={usage} />
          ) : (
            <NoUsageNotice period={period} />
          )}
        </CardContent>
      </Card>
    </>
  )
}

/** How many of the connected devices are on v1, while there is a v1 area to open. */
function V1Share() {
  const { snapshot } = useLiveState()
  const v1 = v1Usage(useRegistry(), snapshot.peers)
  if (!v1.exists) return null

  return (
    <Link
      href={V1_ROUTES.devices.href}
      className="mt-1 block w-fit rounded underline underline-offset-3 hover:text-foreground"
    >
      {v1.online === 0 ? 'Nenhum' : v1.online} na {ROUTES.v1.title}
    </Link>
  )
}

function capitalize(text: string): string {
  return text.charAt(0).toUpperCase() + text.slice(1)
}

/** Always the current month, whatever period is picked: that is what the quota counts. */
function MonthlyQuota({ month, quotaGb }: { month: UsageFromDatabase; quotaGb: number }) {
  const used = month ? month.totalRx + month.totalTx : 0
  const volume = formatVolume(used)
  const percent = Math.min((used / GB / quotaGb) * 100, 100)
  const summary = month
    ? `${volume.value} ${volume.unit} de ${quotaGb} GB (${percent.toFixed(0)}%)`
    : 'O banco não respondeu'

  return (
    <Card className="gap-3">
      <CardHeader className="flex flex-col gap-1 sm:flex-row sm:items-baseline sm:justify-between sm:gap-6">
        <div className="flex flex-col gap-1">
          <CardTitle>Cota do mês</CardTitle>
          <CardDescription>Do dia 1º até hoje, sempre o mês corrente</CardDescription>
        </div>
        <p className="text-sm tabular-nums">{summary}</p>
      </CardHeader>
      {month ? (
        <CardContent>
          <Progress value={percent} aria-label={`Cota do mês: ${summary}`} />
        </CardContent>
      ) : null}
    </Card>
  )
}

/** The aside (legend or totals) is hidden on phones, where it would squeeze the description. */
function ChartHeader({
  title,
  description,
  aside,
}: {
  title: string
  description: string
  aside: ReactNode
}) {
  return (
    <CardHeader className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between sm:gap-6">
      <div className="flex flex-col gap-1">
        <CardTitle>{title}</CardTitle>
        <CardDescription>{description}</CardDescription>
      </div>
      {aside ? <div className="hidden shrink-0 sm:flex">{aside}</div> : null}
    </CardHeader>
  )
}

function RoomKpis({ counts }: { counts: OverviewResponse | null }) {
  const missing = 'O servidor não respondeu'
  return (
    <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
      <Kpi
        label="Contas"
        icon={UserRound}
        value={counts ? `${counts.accounts}` : '—'}
        footer={counts ? 'Entram por e-mail em qualquer dispositivo' : missing}
      />
      <Kpi
        label="Salas"
        icon={DoorOpen}
        value={counts ? `${counts.rooms}` : '—'}
        footer={counts ? 'De até 254 que a wg1 comporta' : missing}
      />
      <Kpi
        label="Nas salas agora"
        icon={Waypoints}
        value={counts ? `${counts.room_connections}` : '—'}
        unit={counts ? 'dispositivos' : undefined}
        footer={counts ? 'Conectados à wg1' : missing}
      />
      <Kpi
        label="Conexões diretas"
        icon={Route}
        value={counts ? `${counts.direct_paths}` : '—'}
        unit={counts ? 'caminhos' : undefined}
        footer={counts ? 'Entre dispositivos, sem passar pelo servidor' : missing}
      />
    </div>
  )
}

function Kpi({
  label,
  icon: Icon,
  iconClassName,
  value,
  unit,
  footer,
}: {
  label: string
  icon: LucideIcon
  iconClassName?: string
  value: string
  unit?: string
  footer: ReactNode
}) {
  return (
    <Card className="gap-3">
      <CardHeader className="flex items-center justify-between gap-2">
        <CardDescription>{label}</CardDescription>
        <Icon className={cn('size-4 text-muted-foreground', iconClassName)} aria-hidden />
      </CardHeader>
      <CardContent className="flex flex-col gap-2">
        <p className="text-3xl font-semibold tracking-tight whitespace-nowrap tabular-nums">
          {value}
          {unit ? (
            <span className="ml-1.5 text-base font-normal tracking-normal text-muted-foreground">
              {unit}
            </span>
          ) : null}
        </p>
        <div className="text-xs text-muted-foreground">{footer}</div>
      </CardContent>
    </Card>
  )
}
