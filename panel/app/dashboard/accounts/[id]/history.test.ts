import { describe, expect, it } from 'vitest'
import type { AuditLogEntry } from '@/lib/audit'
import type { Invite } from '@/lib/invites'
import { accountHistory, accountKey, creationText } from './history'

const entry = (change: Partial<AuditLogEntry>): AuditLogEntry => ({
  id: 'e1',
  at: new Date('2026-12-24T14:08:00Z'),
  actorId: 'rafa',
  action: 'suspendAccount',
  target: 'a1',
  ok: true,
  detail: 'disconnected 2',
  ...change,
})

const devices = [{ id: 'd1', accountId: 'a1', name: 'gabi-pc' }]
const actors = { rafa: 'Rafa', a1: 'Gabi' }

describe('accountHistory', () => {
  const read = (change: Partial<AuditLogEntry>, selfId = 'someone') =>
    accountHistory([entry(change)], { devices, actors, selfId })[0]

  // The page is about one account: naming it on every line would say nothing.
  it('names the device, but not the account whose page it is', () => {
    expect(read({}).text).toBe('Suspendeu a conta')
    expect(read({ action: 'blockDevice', target: 'd1' }).text).toBe(
      'Bloqueou o dispositivo gabi-pc',
    )
  })

  it('tells who, when, what came of it and whether it worked', () => {
    expect(read({})).toMatchObject({
      at: '2026-12-24T14:08:00.000Z',
      actor: 'Rafa',
      ok: true,
      result: 'Caíram 2 conexões',
    })
    expect(read({ ok: false, detail: 'O servidor não respondeu a tempo.' })).toMatchObject({
      ok: false,
      result: 'O servidor não respondeu a tempo.',
    })
  })

  it('calls the admin who is looking "Você", and leaves out who is gone', () => {
    expect(read({}, 'rafa').actor).toBe('Você')
    expect(read({ actorId: 'gone' }).actor).toBeNull()
  })
})

describe('accountKey', () => {
  const invites = [{ id: 'k1', label: 'Primos' }] as Invite[]

  it.each([
    [null, invites, { status: 'none' }],
    ['k1', invites, { status: 'known', id: 'k1', label: 'Primos' }],
    ['k9', invites, { status: 'missing' }],
    ['k1', null, { status: 'unknown' }],
  ] as const)('finds the key %s', (inviteId, list, key) => {
    expect(accountKey(inviteId, list && [...list])).toEqual(key)
  })
})

it.each([
  [{ status: 'known', id: 'k1', label: 'Primos' }, 'Conta criada com a chave Primos'],
  [{ status: 'none' }, 'Conta criada sem chave de acesso'],
  [{ status: 'missing' }, 'Conta criada com uma chave que não está mais em Convites'],
  [{ status: 'unknown' }, 'Conta criada com uma chave de acesso'],
] as const)('says how the account of %o was born', (key, text) => {
  expect(creationText(key)).toBe(text)
})
