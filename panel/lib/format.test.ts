import { afterEach, describe, expect, it, vi } from 'vitest'
import { formatRate, formatSince, formatVolume, maskIp } from './format'

describe('formatRate', () => {
  it.each([0, -1, Number.NaN, Number.POSITIVE_INFINITY])('shows %s bps as 0 kb/s', (bps) => {
    expect(formatRate(bps)).toEqual({ value: '0', unit: 'kb/s' })
  })

  it.each([
    [500_000, '500', 'kb/s'],
    [1_000_000, '1', 'Mb/s'],
    [1_240_000, '1,2', 'Mb/s'],
    [25_000_000, '25', 'Mb/s'],
    [2_500_000_000, '2,5', 'Gb/s'],
  ])('shows %s bps as the app does: %s %s', (bps, value, unit) => {
    expect(formatRate(bps)).toEqual({ value, unit })
  })

  it.each([
    [999_499, '999', 'kb/s'],
    [999_500, '1', 'Mb/s'],
    [999_940_000, '999,9', 'Mb/s'],
    [999_960_000, '1', 'Gb/s'],
  ])('moves to the larger unit when rounding reaches 1000: %s bps is %s %s', (bps, value, unit) => {
    expect(formatRate(bps)).toEqual({ value, unit })
  })
})

describe('formatVolume', () => {
  it.each([0, -1, Number.NaN, Number.POSITIVE_INFINITY])('shows %s bytes as 0 MB', (bytes) => {
    expect(formatVolume(bytes)).toEqual({ value: '0', unit: 'MB' })
  })

  it.each([
    [512, '512', 'B'],
    [1024, '1', 'kB'],
    [1536, '1,5', 'kB'],
    [50 * 1024, '50', 'kB'],
    [500 * 1024, '500', 'kB'],
    [5 * 1024 ** 3, '5', 'GB'],
    [2 * 1024 ** 4, '2', 'TB'],
    [2048 * 1024 ** 4, '2048', 'TB'],
  ])('shows %s bytes in base 1024 as %s %s', (bytes, value, unit) => {
    expect(formatVolume(bytes)).toEqual({ value, unit })
  })

  it.each([
    [1023, '1023', 'B'],
    [1023.5, '1', 'kB'],
    [1023 * 1024, '1023', 'kB'],
    [1024 * 1024 - 1, '1', 'MB'],
    [1024 ** 3 - 1, '1', 'GB'],
    [1023 * 1024 ** 3, '1023', 'GB'],
    [1024 ** 4 - 1, '1', 'TB'],
  ])(
    'moves to the larger unit when rounding reaches 1024: %s bytes is %s %s',
    (bytes, value, unit) => {
      expect(formatVolume(bytes)).toEqual({ value, unit })
    },
  )

  it.each([
    [9.994 * 1024, '9,99', 'kB'],
    [9.996 * 1024, '10', 'kB'],
    [99.94 * 1024, '99,9', 'kB'],
    [99.96 * 1024, '100', 'kB'],
  ])('uses the precision of the rounded value: %s bytes is %s %s', (bytes, value, unit) => {
    expect(formatVolume(bytes)).toEqual({ value, unit })
  })
})

describe('formatSince', () => {
  const NOW = new Date('2026-09-12T12:00:00Z')
  const ago = (seconds: number) => new Date(NOW.getTime() - seconds * 1000).toISOString()

  afterEach(() => {
    vi.useRealTimers()
  })

  it('says never without a date', () => {
    expect(formatSince()).toBe('nunca')
    expect(formatSince('')).toBe('nunca')
  })

  it.each([
    ['a future date', ago(-30)],
    ['an invalid date', 'not a date'],
    ['under five seconds', ago(4)],
  ])('says now for %s', (_, iso) => {
    vi.useFakeTimers()
    vi.setSystemTime(NOW)
    expect(formatSince(iso)).toBe('agora')
  })

  it.each([
    [5, 'há 5 s'],
    [59, 'há 59 s'],
    [60, 'há 1 min'],
    [59 * 60, 'há 59 min'],
    [60 * 60, 'há 1 h'],
    [23 * 60 * 60, 'há 23 h'],
    [24 * 60 * 60, 'há 1 dia'],
    [3 * 24 * 60 * 60, 'há 3 dias'],
  ])('shows %s seconds ago as "%s"', (seconds, expected) => {
    vi.useFakeTimers()
    vi.setSystemTime(NOW)
    expect(formatSince(ago(seconds))).toBe(expected)
  })
})

describe('maskIp', () => {
  it.each([
    ['198.51.100.7', '198.51.x.x'],
    ['2001:db8:1:2::7', '2001:db8:…'],
    ['not-an-ip', 'not-an-ip'],
  ])('masks %s as %s', (ip, masked) => {
    expect(maskIp(ip)).toBe(masked)
  })
})
