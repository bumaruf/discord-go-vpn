'use client'

import { Area, AreaChart, CartesianGrid, XAxis, YAxis } from 'recharts'
import { ChartContainer, ChartTooltip } from '@/components/ui/chart'
import { WINDOW_SIZE, type ThroughputPoint } from '@/hooks/use-live'
import { formatRate } from '@/lib/format'
import { rateAxis } from './axis'
import { GRID, X_AXIS, yAxis } from './chart-style'
import { TRAFFIC_SERIES, TrafficTooltip } from './traffic-series'

interface Sample {
  /** Seconds relative to the latest sample: 0 is now, negative is the past. */
  t: number
  download: number
  upload: number
}

const OLDEST = -(WINDOW_SIZE - 1)

const FILL_OPACITY = { download: 0.1, upload: 0 }

export function Throughput({ history }: { history: ThroughputPoint[] }) {
  const last = history.length - 1
  const data: Sample[] = history.map((p, i) => ({ t: i - last, download: p.down, upload: p.up }))
  const axis = rateAxis(Math.max(...history.flatMap((p) => [p.down, p.up]), 0))

  return (
    <ChartContainer config={TRAFFIC_SERIES} className="aspect-auto h-[146px] w-full">
      <AreaChart
        data={data}
        margin={{ top: 8, right: 0, left: 0, bottom: 0 }}
        aria-label="Download e upload do servidor no último minuto"
      >
        <CartesianGrid {...GRID} />
        {/* A fixed one-minute domain, so the line fills from the right instead of stretching. */}
        <XAxis
          {...X_AXIS}
          dataKey="t"
          type="number"
          domain={[OLDEST, 0]}
          ticks={[OLDEST, 0]}
          tick={EdgeTick}
        />
        <YAxis {...yAxis(axis)} />
        <ChartTooltip
          cursor={{ stroke: 'var(--input)' }}
          isAnimationActive={false}
          content={(props) => (
            <TrafficTooltip<Sample>
              active={props.active}
              payload={props.payload}
              format={formatRate}
              title={(sample) => (sample.t === 0 ? 'Agora' : `Há ${-sample.t} s`)}
            />
          )}
        />
        {(['download', 'upload'] as const).map((key) => (
          <Area
            key={key}
            dataKey={key}
            type="linear"
            stroke={`var(--color-${key})`}
            strokeWidth={2}
            fill={`var(--color-${key})`}
            fillOpacity={FILL_OPACITY[key]}
            dot={false}
            isAnimationActive={false}
          />
        ))}
      </AreaChart>
    </ChartContainer>
  )
}

/** Centered on the plot's edges, the two labels would be cut. */
function EdgeTick({
  x,
  y,
  payload,
}: {
  x?: number | string
  y?: number | string
  payload?: { value: number }
}) {
  const now = payload?.value === 0
  return (
    <text
      x={x}
      y={y}
      dy="0.71em"
      fontSize={X_AXIS.tick.fontSize}
      textAnchor={now ? 'end' : 'start'}
      className="fill-faint"
    >
      {now ? 'agora' : 'há 1 min'}
    </text>
  )
}
