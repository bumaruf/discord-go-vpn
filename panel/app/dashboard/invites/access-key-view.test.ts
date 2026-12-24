import { describe, expect, it } from 'vitest'
import type { Invite } from '@/lib/invites'
import { accessKeyRow, accessKeyState, peopleText } from './access-key-view'

const NOW = new Date('2026-12-24T18:00:00Z').getTime()

function invite(overrides: Partial<Invite> = {}): Invite {
  return {
    id: 'invite-1',
    label: 'Galera do Valheim',
    kind: 'global',
    active: true,
    code: 'SHADE-7KQM-4TXA-P2WD',
    maxSignups: 8,
    signupCount: 7,
    createdAt: new Date('2026-12-06T12:00:00Z'),
    expiresAt: new Date('2026-12-26T12:00:00Z'),
    ...overrides,
  }
}

const past = new Date(NOW)
const taken = { maxSignups: 3, signupCount: 3 }

describe('accessKeyState', () => {
  it.each([
    ['active', 'while there are places and time', {}],
    ['active', 'without a limit or a validity', { maxSignups: null, expiresAt: null }],
    ['full', 'when every place is taken', taken],
    ['expired', 'from the very moment it expires', { expiresAt: past }],
    ['expired', 'even when it is also full', { ...taken, expiresAt: past }],
    ['revoked', 'whatever else happened to it', { ...taken, expiresAt: past, active: false }],
  ] as const)('is %s %s', (state, _when, overrides) => {
    expect(accessKeyState(invite(overrides), NOW)).toBe(state)
  })
})

describe('accessKeyRow', () => {
  it('writes the dates in Brazil, whatever the clock of the Worker', () => {
    const row = accessKeyRow(
      invite({
        createdAt: new Date('2026-12-07T01:00:00Z'),
        expiresAt: new Date('2026-12-27T02:59:00Z'),
      }),
      NOW,
    )
    expect(row).toMatchObject({ created: '06/12/2026', expires: '26/12/2026', state: 'active' })
  })

  it('says when the key never expires', () => {
    expect(accessKeyRow(invite({ expiresAt: null }), NOW).expires).toBe('Sem validade')
  })
})

describe('peopleText', () => {
  it('counts the accounts against the limit, or alone without one', () => {
    expect(peopleText({ signups: 7, maxSignups: 8 })).toBe('7 de 8')
    expect(peopleText({ signups: 7, maxSignups: null })).toBe('7')
  })
})
