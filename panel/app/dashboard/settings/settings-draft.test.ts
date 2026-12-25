import { describe, expect, it } from 'vitest'
import type { ServerSettings } from '@/lib/settings-limits'
import {
  draftErrors,
  draftOf,
  parseDraft,
  settingsChanges,
  stepped,
  type SettingsDraft,
} from './settings-draft'

const saved: ServerSettings = {
  room_creation: 'everyone',
  rooms_per_account: 10,
  default_max_members: 8,
  account_max_leases: 5,
}

const draft = (changed: Partial<SettingsDraft>) => ({ ...draftOf(saved), ...changed })
const changes = (changed: Partial<SettingsDraft>) => settingsChanges(saved, draft(changed))

describe('settingsChanges', () => {
  it('is empty while nothing differs, however the number was typed', () => {
    expect(changes({})).toEqual([])
    expect(changes({ roomsPerAccount: '010' })).toEqual([])
  })

  it('tells what a lower room limit does to who is already past it', () => {
    expect(changes({ roomsPerAccount: '5' })).toEqual([
      {
        title: 'Salas por conta: de 10 para 5',
        effect: 'Quem já tem 5 ou mais fica com as que tem e só não cria nem recebe outras.',
      },
    ])
  })

  it('tells what a higher room limit allows', () => {
    expect(changes({ roomsPerAccount: '20' })[0].effect).toBe(
      'Quem tinha chegado a 10 já pode criar ou receber outras.',
    )
  })

  it('names who creates rooms in the words of the options', () => {
    expect(changes({ roomCreation: 'admins' })).toEqual([
      {
        title: 'Quem cria salas: de Qualquer conta para Só administradores',
        effect: 'As salas que existem continuam, com os mesmos donos.',
      },
    ])
  })

  it('tells that the default of people touches only new rooms', () => {
    expect(changes({ defaultMaxMembers: '12' })).toEqual([
      {
        title: 'Pessoas por sala: de 8 para 12',
        effect: 'Só nas salas novas criadas no padrão. As que existem ficam com o limite que têm.',
      },
    ])
  })

  it('tells that a lower device limit disconnects nobody', () => {
    expect(changes({ accountMaxLeases: '3' })[0]).toEqual({
      title: 'Dispositivos por conta: de 5 para 3',
      effect: 'Ninguém cai agora. O limite vale quando um dispositivo conecta ou reconecta.',
    })
    expect(changes({ accountMaxLeases: '6' })[0].effect).toBe(
      'Quem estava no limite de 5 já pode conectar outro dispositivo.',
    )
  })

  it('lists every change in the order of the page, leaving out an invalid number', () => {
    const all = changes({ accountMaxLeases: '3', roomsPerAccount: '0', roomCreation: 'admins' })
    expect(all.map((c) => c.title.split(':')[0])).toEqual([
      'Quem cria salas',
      'Dispositivos por conta',
    ])
  })
})

describe('draftErrors', () => {
  it.each(['', '0', '255', '5.5', '1e1', '-3', 'x'])('refuses %o rooms per account', (typed) => {
    expect(draftErrors(draft({ roomsPerAccount: typed }))).toEqual({
      roomsPerAccount: 'Use um número inteiro de 1 a 254.',
    })
  })

  it('accepts the ends of each range', () => {
    expect(
      draftErrors(
        draft({ roomsPerAccount: '254', defaultMaxMembers: '2', accountMaxLeases: '50' }),
      ),
    ).toEqual({})
  })
})

describe('parseDraft', () => {
  it('is what the server saves', () => {
    expect(parseDraft(draft({ roomsPerAccount: '5' }))).toEqual({ ...saved, rooms_per_account: 5 })
  })

  it('is null when anything is invalid', () => {
    expect(parseDraft(draft({ accountMaxLeases: '51' }))).toBeNull()
    expect(parseDraft(draft({ roomCreation: 'nobody' as 'admins' }))).toBeNull()
  })
})

describe('stepped', () => {
  const limits = { min: 2, max: 253 }

  it('moves by one inside the range', () => {
    expect(stepped('8', 1, limits)).toBe('9')
    expect(stepped('2', -1, limits)).toBe('2')
    expect(stepped('253', 1, limits)).toBe('253')
  })

  it('brings an invalid number back to the range', () => {
    expect(stepped('900', -1, limits)).toBe('253')
    expect(stepped('', 1, limits)).toBe('2')
  })
})
