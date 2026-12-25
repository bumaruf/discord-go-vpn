import type { Axis } from './axis'

const TICK = { fill: 'var(--faint)', fontSize: 11 }

export const GRID = { vertical: false, stroke: 'var(--secondary)' }

export const X_AXIS = {
  height: 26,
  tick: TICK,
  tickLine: false,
  tickMargin: 6,
  axisLine: { stroke: 'var(--input)' },
}

/** As wide as its longest label, so the plot starts right after it. */
export function yAxis({ ticks, format }: Axis) {
  const longest = Math.max(...ticks.map((tick) => format(tick).length))
  return {
    width: longest * 6.5 + 8,
    domain: [0, ticks[ticks.length - 1]],
    ticks,
    interval: 0 as const,
    tick: TICK,
    // Recharts breaks a label at its spaces.
    tickFormatter: (value: number) => format(value).replace(' ', '\u00a0'),
    tickLine: false,
    axisLine: false,
  }
}
