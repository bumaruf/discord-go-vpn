import { describe, expect, it } from 'vitest'
import { groupByOwner, ownerChip } from './owner-groups'
import type { ListedDevice } from './listed-devices'

function device(id: string, accountId: string): ListedDevice {
  return { id, accountId, name: id }
}

function summarize(groups: ReturnType<typeof groupByOwner>) {
  return groups.map((group) => ({
    id: group.id,
    label: group.label,
    devices: group.devices.map((d) => d.id),
  }))
}

describe('groupByOwner', () => {
  it('groups devices by account, largest group first', () => {
    const devices = [device('a', 'ana'), device('b', 'bia'), device('c', 'bia')]

    expect(summarize(groupByOwner(devices, { ana: 'Ana', bia: 'Bia' }))).toEqual([
      { id: 'account:bia', label: 'Bia', devices: ['b', 'c'] },
      { id: 'account:ana', label: 'Ana', devices: ['a'] },
    ])
  })

  it('labels an account missing from the database as removed', () => {
    const [group] = groupByOwner([device('a', 'deleted')], {})
    expect(group.label).toBe('Conta removida')
  })

  it("doesn't call an account removed when the database did not answer", () => {
    const groups = groupByOwner([device('a', 'ana')], null)
    expect(groups.map((group) => group.label)).toEqual(['Conta desconhecida'])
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
