import { describe, expect, it } from 'vitest'
import { devicesInScope, linkedScope, scopeOf } from './device-scope'
import type { ListedDevice } from './listed-devices'

function device(id: string, extra: Partial<ListedDevice> = {}): ListedDevice {
  return { id, name: id, ...extra }
}

const account = device('account', { accountId: 'acc' })
const adopted = device('adopted', { accountId: 'acc', inviteId: 'inv' })
const token = device('token', { inviteId: 'inv' })
const orphan = device('orphan')
const all = [account, adopted, token, orphan]

describe('scopeOf', () => {
  it("puts an account's device with the accounts, whatever invite it keeps", () => {
    expect(scopeOf(account)).toBe('accounts')
    expect(scopeOf(adopted)).toBe('accounts')
  })

  it('puts a device with an invite and no account with the tokens', () => {
    expect(scopeOf(token)).toBe('invites')
  })

  it('puts a device with neither with the accounts', () => {
    expect(scopeOf(orphan)).toBe('accounts')
  })
})

describe('devicesInScope', () => {
  it('lists every device in exactly one of the scopes', () => {
    const accounts = devicesInScope(all, 'accounts')
    const invites = devicesInScope(all, 'invites')

    expect(accounts).toEqual([account, adopted, orphan])
    expect(invites).toEqual([token])
  })
})

describe('linkedScope', () => {
  const link = (query: string) => linkedScope(new URLSearchParams(query), all)

  it('sends a link to a device to the list it is on', () => {
    expect(link('device=token')).toBe('invites')
    expect(link('device=adopted&invite=inv')).toBe('accounts')
  })

  it('sends a filter that names only one kind of owner to the list that has it', () => {
    expect(link('invite=inv')).toBe('invites')
    expect(link('invite=account:acc,none')).toBe('accounts')
  })

  it('leaves any other link where it is', () => {
    expect(link('')).toBeNull()
    expect(link('device=gone&status=online')).toBeNull()
    expect(link('invite=inv,account:acc')).toBeNull()
  })
})
