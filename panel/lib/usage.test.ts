import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import accountUsageFixture from '../../testdata/contracts/panel-account-usage.json'
import usageFixture from '../../testdata/contracts/panel-usage.json'
import { readProvisiond } from './provisiond'
import { findAccountUsage, findDeviceUsage, findServerUsage, type UsageResponse } from './usage'

vi.mock('./provisiond', () => ({ readProvisiond: vi.fn() }))

const NOW = new Date('2026-09-03T12:00:00Z')
const FIRST_DAY = '2026-08-05'
const TODAY = '2026-09-03'

function answering(days: UsageResponse['days']) {
  vi.mocked(readProvisiond).mockResolvedValue({ days })
}

beforeEach(() => {
  vi.useFakeTimers()
  vi.setSystemTime(NOW)
  vi.spyOn(console, 'error').mockImplementation(() => {})
  vi.mocked(readProvisiond).mockReset()
})

afterEach(() => {
  vi.useRealTimers()
  vi.restoreAllMocks()
})

describe('findDeviceUsage', () => {
  it('asks for the device over the last 30 UTC days', async () => {
    answering([])

    await findDeviceUsage('dev 1', '30d')

    expect(readProvisiond).toHaveBeenCalledWith(`/admin/usage?from=${FIRST_DAY}&device=dev+1`)
  })

  it('returns every day of the period, filling days without traffic with zeros', async () => {
    answering([{ day: TODAY, rx_bytes: 300, tx_bytes: 30 }])

    const usage = await findDeviceUsage('dev1', '30d')

    expect(usage?.days).toHaveLength(30)
    expect(usage?.days[0]).toEqual({ day: FIRST_DAY, rxBytes: 0, txBytes: 0 })
    expect(usage?.days.at(-1)).toEqual({ day: TODAY, rxBytes: 300, txBytes: 30 })
    expect(usage?.totalRx).toBe(300)
    expect(usage?.totalTx).toBe(30)
  })

  it.each([
    ['today', TODAY, 1],
    ['7d', '2026-08-28', 7],
  ] as const)('over %s asks from %s and returns %i days', async (period, from, length) => {
    answering([])

    const usage = await findDeviceUsage('dev1', period)

    expect(readProvisiond).toHaveBeenCalledWith(`/admin/usage?from=${from}&device=dev1`)
    expect(usage?.days).toHaveLength(length)
    expect(usage?.days.at(-1)?.day).toBe(TODAY)
  })

  it('over all starts at the first day with usage', async () => {
    answering([
      { day: '2026-08-30', rx_bytes: 100, tx_bytes: 10 },
      { day: TODAY, rx_bytes: 300, tx_bytes: 30 },
    ])

    const usage = await findDeviceUsage('dev1', 'all')

    expect(readProvisiond).toHaveBeenCalledWith('/admin/usage?from=2000-01-01&device=dev1')
    expect(usage?.days.map((d) => d.day)).toEqual([
      '2026-08-30',
      '2026-08-31',
      '2026-09-01',
      '2026-09-02',
      TODAY,
    ])
    expect(usage?.totalRx).toBe(400)
  })

  it('over all without usage returns today alone', async () => {
    answering([])

    const usage = await findDeviceUsage('dev1', 'all')

    expect(usage?.days).toEqual([{ day: TODAY, rxBytes: 0, txBytes: 0 }])
  })

  it('reads the wire shape provisiond sends', async () => {
    vi.setSystemTime(new Date('2026-09-12T12:00:00Z'))
    vi.mocked(readProvisiond).mockResolvedValue(usageFixture)

    const usage = await findDeviceUsage('dev1', '30d')

    expect(usage?.days.slice(-2)).toEqual([
      { day: '2026-09-11', rxBytes: 1048576, txBytes: 524288 },
      { day: '2026-09-12', rxBytes: 2097152, txBytes: 0 },
    ])
  })

  it('returns null when provisiond fails', async () => {
    vi.mocked(readProvisiond).mockRejectedValue(new Error('down'))
    expect(await findDeviceUsage('dev1', '30d')).toBeNull()
  })
})

describe('findServerUsage', () => {
  it('reads the month and the period in one request from the earlier first day', async () => {
    answering([
      { day: '2026-08-31', rx_bytes: 5000, tx_bytes: 500 },
      { day: '2026-09-01', rx_bytes: 7000, tx_bytes: 700 },
      { day: TODAY, rx_bytes: 3000, tx_bytes: 300 },
    ])

    const { month, selected } = await findServerUsage('30d')

    expect(readProvisiond).toHaveBeenCalledTimes(1)
    expect(readProvisiond).toHaveBeenCalledWith(`/admin/usage?from=${FIRST_DAY}`)
    expect(month?.days).toEqual([
      { day: '2026-09-01', rxBytes: 7000, txBytes: 700 },
      { day: '2026-09-02', rxBytes: 0, txBytes: 0 },
      { day: TODAY, rxBytes: 3000, txBytes: 300 },
    ])
    expect(month?.totalRx).toBe(10000)
    expect(selected?.days).toHaveLength(30)
    expect(selected?.totalRx).toBe(15000)
  })

  it('starts at the 1st when the month is longer than the period', async () => {
    vi.setSystemTime(new Date('2026-08-31T23:59:00Z'))
    answering([])

    const { month, selected } = await findServerUsage('30d')

    expect(readProvisiond).toHaveBeenCalledWith('/admin/usage?from=2026-08-01')
    expect(month?.days).toHaveLength(31)
    expect(selected?.days).toHaveLength(30)
  })

  it.each([
    ['2026-09-01T00:30:00Z', '2026-09-01', 1],
    ['2026-09-23T12:00:00Z', '2026-09-23', 23],
  ])('on %s spans the month up to %s', async (now, lastDay, length) => {
    vi.setSystemTime(new Date(now))
    answering([])

    const { month } = await findServerUsage('30d')

    expect(month?.days).toHaveLength(length)
    expect(month?.days[0].day).toBe(`${lastDay.slice(0, 7)}-01`)
    expect(month?.days.at(-1)?.day).toBe(lastDay)
  })

  it('keeps the month whole when the period is shorter', async () => {
    answering([
      { day: '2026-09-01', rx_bytes: 7000, tx_bytes: 700 },
      { day: TODAY, rx_bytes: 3000, tx_bytes: 300 },
    ])

    const { month, selected } = await findServerUsage('today')

    expect(readProvisiond).toHaveBeenCalledWith('/admin/usage?from=2026-09-01')
    expect(month?.totalRx).toBe(10000)
    expect(selected?.days).toEqual([{ day: TODAY, rxBytes: 3000, txBytes: 300 }])
  })

  it('returns null for both when provisiond fails', async () => {
    vi.mocked(readProvisiond).mockRejectedValue(new Error('down'))
    expect(await findServerUsage('30d')).toEqual({ month: null, selected: null })
  })
})

describe('findAccountUsage', () => {
  it('reads each account from the contract, what the server sent being its download', async () => {
    vi.mocked(readProvisiond).mockResolvedValue(accountUsageFixture)

    expect(await findAccountUsage('30d')).toEqual([
      { accountId: '65f1a2b3c4d5e6f7a8b9c0a1', download: 8388608, upload: 1048576 },
      { accountId: '65f1a2b3c4d5e6f7a8b9c0a2', download: 0, upload: 2097152 },
    ])
  })

  it.each([
    ['today', TODAY],
    ['30d', FIRST_DAY],
    ['all', '2000-01-01'],
  ] as const)('over %s asks from %s', async (period, from) => {
    vi.mocked(readProvisiond).mockResolvedValue({ accounts: [] })

    expect(await findAccountUsage(period)).toEqual([])

    expect(readProvisiond).toHaveBeenCalledWith(`/admin/usage/accounts?from=${from}`)
  })

  it('is null when provisiond does not answer', async () => {
    vi.mocked(readProvisiond).mockRejectedValue(new Error('down'))
    expect(await findAccountUsage('30d')).toBeNull()
  })
})
