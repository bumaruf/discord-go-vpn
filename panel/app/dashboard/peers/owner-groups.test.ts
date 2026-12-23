import { describe, expect, it } from 'vitest'
import { groupByOwner, ownerChip } from './owner-groups'
import type { ListedDevice } from './listed-devices'

function device(id: string, accountId?: string, inviteId?: string): ListedDevice {
  return { id, inviteId, accountId, name: id }
}

function summarize(groups: ReturnType<typeof groupByOwner>) {
  return groups.map((group) => ({
    id: group.id,
    label: group.label,
    devices: group.devices.map((d) => d.id),
  }))
}

describe('groupByOwner', () => {
  it('groups devices by account, whatever token they came from, largest group first', () => {
    const devices = [device('a', 'ana'), device('b', 'bia', 'old'), device('c', 'bia')]

    expect(summarize(groupByOwner(devices, { ana: 'Ana', bia: 'Bia' }))).toEqual([
      { id: 'account:bia', label: 'Bia', devices: ['b', 'c'] },
      { id: 'account:ana', label: 'Ana', devices: ['a'] },
    ])
  })

  it('puts devices without an account last, even when their group is the largest', () => {
    const devices = [device('a'), device('b', undefined, 'old'), device('c', 'ana')]

    expect(summarize(groupByOwner(devices, { ana: 'Ana' }))).toEqual([
      { id: 'account:ana', label: 'Ana', devices: ['c'] },
      { id: '', label: 'Sem conta', devices: ['a', 'b'] },
    ])
  })

  it('labels an account missing from the database as removed', () => {
    const [group] = groupByOwner([device('a', 'deleted')], {})
    expect(group.label).toBe('Conta removida')
  })

  it("doesn't call an account removed when the database did not answer", () => {
    const groups = groupByOwner([device('a', 'ana'), device('b')], null)
    expect(groups.map((group) => group.label)).toEqual(['Conta desconhecida', 'Sem conta'])
  })

  it('returns no groups without devices', () => {
    expect(groupByOwner([], {})).toEqual([])
  })
})

describe('ownerChip', () => {
  it('says that the filter is an account', () => {
    expect(ownerChip('account:acc1', 'Ana')).toBe('Conta: Ana')
    expect(ownerChip('', 'Sem conta')).toBe('Sem conta')
  })
})
