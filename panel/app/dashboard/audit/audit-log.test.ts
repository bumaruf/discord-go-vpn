import { describe, expect, it } from 'vitest'
import type { AuditLogEntry } from '@/lib/audit'
import {
  AUDIT_KINDS,
  auditHref,
  auditKindActions,
  groupByDay,
  momentText,
  parseAuditKind,
  parseBefore,
  previousSettings,
} from './audit-log'

const entry = (id: string, at: string, over: Partial<AuditLogEntry> = {}): AuditLogEntry => ({
  id,
  at: new Date(at),
  actorId: 'admin',
  action: 'suspendAccount',
  target: 'a1',
  ok: true,
  detail: '',
  ...over,
})

describe('groupByDay', () => {
  it('splits the days in São Paulo, keeping the order', () => {
    const now = new Date('2026-12-24T18:00:00Z')
    const days = groupByDay(
      [
        entry('5', '2026-12-24T16:52:00Z'),
        entry('4', '2026-12-24T03:00:00Z'),
        entry('3', '2026-12-24T02:59:00Z'),
        entry('2', '2026-12-22T19:02:00Z'),
        entry('1', '2025-12-31T12:00:00Z'),
      ],
      now,
    )

    expect(days.map(({ title, entries }) => [title, entries.map((e) => [e.id, e.time])])).toEqual([
      [
        'Hoje',
        [
          ['5', '13:52'],
          ['4', '00:00'],
        ],
      ],
      ['Ontem, 23/12', [['3', '23:59']]],
      ['22/12', [['2', '16:02']]],
      ['31/12/2025', [['1', '09:00']]],
    ])
  })

  it('knows yesterday across the year', () => {
    const [day] = groupByDay([entry('1', '2026-12-31T15:00:00Z')], new Date('2027-01-01T15:00:00Z'))
    expect(day.title).toBe('Ontem, 31/12')
  })
})

describe('momentText', () => {
  it.each([
    ['2026-12-24T14:08:00Z', 'hoje, 11:08'],
    ['2026-12-24T01:40:00Z', 'ontem, 22:40'],
    ['2026-12-22T19:02:00Z', '22/12, 16:02'],
    ['2025-12-22T19:02:00Z', '22/12/2025, 16:02'],
  ])('writes %s', (at, text) => {
    expect(momentText(new Date(at), new Date('2026-12-24T18:00:00Z'))).toBe(text)
  })
})

describe('the kinds', () => {
  it('cover every action once', () => {
    const others = AUDIT_KINDS.filter((kind) => kind !== 'all').flatMap(auditKindActions)
    expect(others.toSorted()).toEqual(auditKindActions('all').toSorted())
  })

  it('fall back to everything', () => {
    expect(parseAuditKind('rooms')).toBe('rooms')
    expect(parseAuditKind('nope')).toBe('all')
    expect(parseAuditKind(undefined)).toBe('all')
    expect(parseAuditKind(['rooms', 'all'])).toBe('all')
  })
})

describe('parseBefore', () => {
  it('takes only an entry id, which the server would refuse otherwise', () => {
    expect(parseBefore('65f1a2b3c4d5e6f7a8b9c0f2')).toBe('65f1a2b3c4d5e6f7a8b9c0f2')
    expect(parseBefore('x')).toBeUndefined()
    expect(parseBefore(undefined)).toBeUndefined()
  })
})

describe('auditHref', () => {
  it('leaves the defaults out', () => {
    expect(auditHref('all')).toBe('/dashboard/audit')
    expect(auditHref('rooms')).toBe('/dashboard/audit?kind=rooms')
    expect(auditHref('rooms', 'abc')).toBe('/dashboard/audit?kind=rooms&before=abc')
  })
})

describe('previousSettings', () => {
  it('finds the last save that worked before each one', () => {
    const save = (id: string, ok = true) =>
      entry(id, '2026-12-24T12:00:00Z', { action: 'saveSettings', ok })
    const log = [save('4'), save('3', false), entry('2', '2026-12-24T12:00:00Z'), save('1')]

    const previous = previousSettings(log)
    expect(previous.get('4')?.id).toBe('1')
    expect(previous.has('1')).toBe(false)
  })
})
