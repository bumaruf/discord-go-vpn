import { formatRate, formatVolume, type Measured } from '@/lib/format'

/** A scale of three lines: zero, the middle and a round top. */
export interface Axis {
  ticks: [number, number, number]
  /** The unit is written only on the top line. */
  format: (value: number) => string
}

const RATE_SIZES = [1e3, 1e6, 1e9]
const VOLUME_SIZES = [1, 1024, 1024 ** 2, 1024 ** 3, 1024 ** 4]

/** Each has a half that is just as easy to read. */
const ROUND_TOPS = [1, 1.2, 1.6, 2, 3, 4, 6, 8, 10]

const number = new Intl.NumberFormat('pt-BR', { useGrouping: false, maximumFractionDigits: 2 })

export function rateAxis(max: number): Axis {
  return axis(max, RATE_SIZES, formatRate)
}

export function volumeAxis(max: number): Axis {
  return axis(max, VOLUME_SIZES, formatVolume)
}

function axis(max: number, sizes: number[], format: (value: number) => Measured): Axis {
  const [top, size] = roundTop(Math.max(max, 10 * sizes[0]), sizes)
  const measured = format(top)

  return {
    ticks: [0, top / 2, top],
    format: (value) => {
      if (value === 0) return '0'
      return value === top ? `${measured.value} ${measured.unit}` : number.format(value / size)
    },
  }
}

function roundTop(max: number, sizes: number[]): [top: number, size: number] {
  const i = sizes.findLastIndex((size) => max >= size)
  const inUnit = max / sizes[i]
  const magnitude = 10 ** Math.floor(Math.log10(inUnit))
  const top = ROUND_TOPS.find((n) => n * magnitude >= inUnit)! * magnitude * sizes[i]

  const next = sizes[i + 1]
  return next !== undefined && top >= next ? [next, next] : [top, sizes[i]]
}

/** Up to `count` of the items, always with the first and the last. */
export function evenlySpaced<Item>(items: Item[], count: number): Item[] {
  if (items.length <= count) return items
  return Array.from(
    { length: count },
    (_, i) => items[Math.round((i * (items.length - 1)) / (count - 1))],
  )
}
