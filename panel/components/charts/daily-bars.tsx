'use client'

import { Bar, BarChart, CartesianGrid, Rectangle, XAxis, YAxis, type BarShapeProps } from 'recharts'
import { ChartContainer, ChartTooltip } from '@/components/ui/chart'
import type { UsageSummary } from '@/lib/usage'
import { usagePeriodPhrase, type UsagePeriod } from '@/lib/usage-period'
import { formatVolume } from '@/lib/format'
import { cn } from '@/lib/utils'
import { evenlySpaced, volumeAxis } from './axis'
import { GRID, X_AXIS, yAxis } from './chart-style'
import { TRAFFIC_SERIES, TrafficLegend, TrafficTooltip } from './traffic-series'

interface DayUsage {
  day: string
  download: number
  upload: number
}

const shortDate = new Intl.DateTimeFormat('pt-BR', { day: '2-digit', month: '2-digit' })
const longDate = new Intl.DateTimeFormat('pt-BR', {
  weekday: 'short',
  day: 'numeric',
  month: 'long',
})

// A bare date parses as UTC midnight, which Brazilian time zones show as the day before.
function parseDay(day: string): Date {
  return new Date(`${day}T12:00:00`)
}

/** A week fits whole; longer periods get a few days, evenly apart. */
const dayLabels = (days: number) => (days <= 7 ? days : 5)

export function DailyBars({
  summary,
  className,
  legend = true,
}: {
  summary: UsageSummary
  /** Changes the height, which counts the line of days. */
  className?: string
  /** `false` where the page already shows one. */
  legend?: boolean
}) {
  // The server's tx is the user's download; swapped, the chart would still look plausible.
  const data: DayUsage[] = summary.days.map((d) => ({
    day: d.day,
    download: d.txBytes,
    upload: d.rxBytes,
  }))
  const axis = volumeAxis(Math.max(...data.map((d) => d.download + d.upload), 0))

  return (
    <div className="flex flex-col gap-3">
      <ChartContainer
        config={TRAFFIC_SERIES}
        className={cn('aspect-auto h-[206px] w-full', className)}
      >
        <BarChart
          data={data}
          margin={{ top: 8, right: 12, left: 0, bottom: 0 }}
          barCategoryGap="12%"
          aria-label={chartName(summary)}
        >
          <CartesianGrid {...GRID} />
          <XAxis
            {...X_AXIS}
            dataKey="day"
            ticks={evenlySpaced(
              data.map((d) => d.day),
              dayLabels(data.length),
            )}
            interval={0}
            tickFormatter={(day: string) => shortDate.format(parseDay(day))}
          />
          <YAxis {...yAxis(axis)} />
          <ChartTooltip
            cursor={{ fill: 'var(--muted)', fillOpacity: 0.6 }}
            isAnimationActive={false}
            content={(props) => (
              <TrafficTooltip<DayUsage>
                active={props.active}
                payload={props.payload}
                format={formatVolume}
                title={(usage) => longDate.format(parseDay(usage.day))}
              />
            )}
          />
          <Bar
            dataKey="download"
            stackId="traffic"
            fill="var(--color-download)"
            maxBarSize={22}
            shape={DownloadBar}
            isAnimationActive={false}
          />
          <Bar
            dataKey="upload"
            stackId="traffic"
            fill="var(--color-upload)"
            maxBarSize={22}
            shape={UploadBar}
            isAnimationActive={false}
          />
        </BarChart>
      </ChartContainer>
      {legend ? <TrafficLegend /> : null}
    </div>
  )
}

function chartName({ days }: UsageSummary): string {
  const [first, last] = [days[0], days[days.length - 1]].map((d) =>
    shortDate.format(parseDay(d.day)),
  )
  return days.length === 1 ? `Consumo de ${first}` : `Consumo por dia, de ${first} a ${last}`
}

const SEGMENT_GAP = 2
const ROUNDED_TOP: [number, number, number, number] = [3, 3, 0, 0]

function DownloadBar({ x, y, width, height, fill, payload }: BarShapeProps) {
  const onTop = (payload as DayUsage).upload === 0
  return <Rectangle {...{ x, y, width, height, fill }} radius={onTop ? ROUNDED_TOP : 0} />
}

/** Gives up its lowest pixels for the gap, so the stack still ends at the day's total. */
function UploadBar({ x, y, width, height, fill, payload }: BarShapeProps) {
  const gap = (payload as DayUsage).download > 0 ? SEGMENT_GAP : 0
  const visible = height > 0 ? Math.max(height - gap, 1) : 0
  return <Rectangle {...{ x, y, width, height: visible, fill }} radius={ROUNDED_TOP} />
}

export function ChartNotice({ message }: { message: string }) {
  return (
    <p className="flex min-h-28 items-center justify-center px-4 text-center text-[13px] text-balance text-muted-foreground">
      {message}
    </p>
  )
}

export function NoUsageNotice({ period }: { period: UsagePeriod }) {
  return <ChartNotice message={`Nenhum consumo registrado ${usagePeriodPhrase(period)}.`} />
}
