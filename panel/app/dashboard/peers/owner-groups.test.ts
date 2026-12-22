import { describe, expect, it } from 'vitest'
import { groupByOwner, ownerChip, type OwnerLabels } from './owner-groups'
import type { ListedDevice } from './listed-devices'

function device(id: string, inviteId?: string, accountId?: string): ListedDevice {
  return { id, inviteId, accountId, name: id }
}

const invites = (labels: Record<string, string>): OwnerLabels => ({ invites: labels, accounts: {} })

function summarize(groups: ReturnType<typeof groupByOwner>) {
  return groups.map((group) => ({
    id: group.id,
    label: group.label,
    devices: group.devices.map((d) => d.id),
  }))
}

describe('groupByOwner', () => {
  it('groups devices by invite with the invite label, largest group first', () => {
    const devices = [device('a', 'small'), device('b', 'large'), device('c', 'large')]

    const groups = groupByOwner(devices, invites({ small: 'team B', large: 'team A' }))

    expect(summarize(groups)).toEqual([
      { id: 'large', label: 'team A', devices: ['b', 'c'] },
      { id: 'small', label: 'team B', devices: ['a'] },
    ])
  })

  it('puts devices without an invite last, even when their group is the largest', () => {
    const devices = [device('a'), device('b'), device('c', 'invite')]

    const groups = groupByOwner(devices, invites({ invite: 'personal' }))

    expect(summarize(groups)).toEqual([
      { id: 'invite', label: 'personal', devices: ['c'] },
      { id: '', label: 'Sem conta', devices: ['a', 'b'] },
    ])
  })

  it('labels an invite missing from the database as removed', () => {
    const groups = groupByOwner([device('a', 'deleted')], invites({}))

    expect(summarize(groups)).toEqual([{ id: 'deleted', label: 'Token removido', devices: ['a'] }])
  })

  it("doesn't call an owner removed when the database did not answer", () => {
    const groups = groupByOwner(
      [device('a', 'inv'), device('b', undefined, 'acc'), device('c')],
      null,
    )

    expect(groups.map((group) => group.label)).toEqual([
      'Token desconhecido',
      'Conta desconhecida',
      'Sem conta',
    ])
  })

  it('groups account devices by account, whatever invite they came from', () => {
    const devices = [device('a', 'old', 'bia'), device('b', undefined, 'bia'), device('c', 'old')]

    const groups = groupByOwner(devices, { invites: { old: 'Família' }, accounts: { bia: 'bia' } })

    expect(summarize(groups)).toEqual([
      { id: 'account:bia', label: 'bia', devices: ['a', 'b'] },
      { id: 'old', label: 'Família', devices: ['c'] },
    ])
  })

  it('returns no groups without devices', () => {
    expect(groupByOwner([], invites({}))).toEqual([])
  })
})

describe('ownerChip', () => {
  it('names an account as an account and a v1 invite as a token', () => {
    expect(ownerChip('account:acc1', 'Ana')).toBe('Conta: Ana')
    expect(ownerChip('inv1', 'Família')).toBe('Token: Família')
    expect(ownerChip('', 'Sem conta')).toBe('Sem conta')
  })
})
