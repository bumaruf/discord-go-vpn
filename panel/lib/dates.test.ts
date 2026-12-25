import { describe, expect, it } from 'vitest'
import {
  formatDay,
  formatDayTitle,
  formatMoment,
  formatMomentInSentence,
  formatSeen,
  formatShortDay,
} from './dates'

// 24/12 at 12:00 in São Paulo.
const now = new Date('2026-12-24T15:00:00Z')

describe('formatMoment', () => {
  it.each([
    ['2026-12-24T14:08:00Z', 'hoje, 11:08'],
    ['2026-12-24T02:59:00Z', 'ontem, 23:59'],
    ['2026-12-14T23:14:00Z', '14/12, 20:14'],
    ['2025-12-14T23:14:00Z', '14/12/2025, 20:14'],
    ['2026-12-24T15:00:03Z', 'hoje, 12:00'],
  ])('writes %s as %s', (iso, text) => {
    expect(formatMoment(iso, now)).toBe(text)
  })
})

describe('formatMomentInSentence', () => {
  it.each([
    ['2026-12-24T14:08:00Z', 'hoje às 11:08'],
    ['2026-12-23T04:00:00Z', 'ontem à 01:00'],
    ['2026-12-14T23:14:00Z', 'em 14/12 às 20:14'],
  ])('writes %s as %s', (iso, text) => {
    expect(formatMomentInSentence(iso, now)).toBe(text)
  })
})

describe('formatSeen', () => {
  it('counts the calendar days, not the hours', () => {
    expect(formatSeen('2026-12-24T14:08:00Z', now)).toBe('hoje, 11:08')
    expect(formatSeen('2026-12-23T12:00:00Z', now)).toBe('ontem, 09:00')
    expect(formatSeen('2026-12-22T23:00:00Z', now)).toBe('há 2 dias')
    expect(formatSeen(undefined, now)).toBe('nunca')
  })
})

it('writes a day in full, in the time of São Paulo', () => {
  expect(formatDay('2026-12-15T01:00:00Z')).toBe('14/12/2026')
})

describe('formatShortDay', () => {
  it('is the day in São Paulo, with the year only when it is another', () => {
    expect(formatShortDay('2026-12-16T01:30:00Z', now)).toBe('15/12')
    expect(formatShortDay('2025-12-16T12:00:00Z', now)).toBe('16/12/2025')
  })
})

describe('formatDayTitle', () => {
  it.each([
    ['2026-12-24T14:08:00Z', 'Hoje'],
    ['2026-12-24T01:40:00Z', 'Ontem, 23/12'],
    ['2026-12-22T19:02:00Z', '22/12'],
    ['2025-12-22T19:02:00Z', '22/12/2025'],
  ])('heads %s as %s', (at, title) => {
    expect(formatDayTitle(new Date(at), now)).toBe(title)
  })
})
