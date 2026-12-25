import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { UsageSummary } from '@/lib/usage'
import { readDevicesUsage } from './device-usage'
import { lastDays, sumUsage } from './usage-sums'

const findDeviceUsage = vi.hoisted(() => vi.fn())
vi.mock('server-only', () => ({}))
vi.mock('@/lib/usage', () => ({ findDeviceUsage }))

const summary = (...days: [string, number, number][]): UsageSummary => ({
  days: days.map(([day, rxBytes, txBytes]) => ({ day, rxBytes, txBytes })),
  totalRx: days.reduce((sum, [, rx]) => sum + rx, 0),
  totalTx: days.reduce((sum, [, , tx]) => sum + tx, 0),
})

beforeEach(() => {
  findDeviceUsage.mockReset()
})

describe('sumUsage', () => {
  it('adds the devices day by day, from the first that had usage', () => {
    expect(
      sumUsage([
        summary(['2026-12-24', 1, 10]),
        summary(['2026-12-23', 2, 20], ['2026-12-24', 3, 30]),
      ]),
    ).toEqual(summary(['2026-12-23', 2, 20], ['2026-12-24', 4, 40]))
  })

  it('is unknown when one device is, instead of a smaller sum', () => {
    expect(sumUsage([summary(['2026-12-24', 1, 10]), null])).toBeNull()
  })

  it('is empty for an account without devices', () => {
    expect(sumUsage([])).toEqual({ days: [], totalRx: 0, totalTx: 0 })
  })
})

it('keeps the last days, with their own totals', () => {
  const all = summary(['2026-12-22', 5, 50], ['2026-12-23', 2, 20], ['2026-12-24', 3, 30])
  expect(lastDays(all, 2)).toEqual(summary(['2026-12-23', 2, 20], ['2026-12-24', 3, 30]))
})

describe('readDevicesUsage', () => {
  // The table always shows 30 days, so a shorter period is cut from the same answer.
  it.each([
    ['today', '30d'],
    ['7d', '30d'],
    ['30d', '30d'],
    ['all', 'all'],
  ] as const)('reads %s with one request per device', async (period, read) => {
    findDeviceUsage.mockImplementation(async (id: string) =>
      id === 'd1' ? summary(['2026-12-24', 1, 10]) : null,
    )
    expect(await readDevicesUsage(['d1', 'd2'], period)).toEqual({
      d1: summary(['2026-12-24', 1, 10]),
      d2: null,
    })
    expect(findDeviceUsage.mock.calls).toEqual([
      ['d1', read],
      ['d2', read],
    ])
  })

  it('never has more than six requests open', async () => {
    let open = 0
    let most = 0
    findDeviceUsage.mockImplementation(async () => {
      most = Math.max(most, ++open)
      await new Promise((resolve) => setTimeout(resolve, 1))
      open--
      return summary()
    })
    const ids = Array.from({ length: 20 }, (_, i) => `d${i}`)
    expect(Object.keys(await readDevicesUsage(ids, '30d'))).toHaveLength(20)
    expect(most).toBe(6)
  })
})
