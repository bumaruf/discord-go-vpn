import { describe, expect, expectTypeOf, it } from 'vitest'
import roomsFixture from '../../../../testdata/contracts/rooms.json'
import type { Member, Network, Room, RoomPreview } from './api'
import { invitationText, memberStatus, people, roomHeading, roomLink, roomPresence, roomSummary, seats, shownRoom } from './rooms'

function member(account_id: string, online: boolean, owner = false): Member {
  return { account_id, nickname: account_id, address: '10.20.1.1', owner, online, switched_off: false }
}

function room(members: Member[], extra: Partial<Room> = {}): Room {
  return {
    id: 'r1',
    name: 'Sexta do Valheim',
    code: 'K7Q4MX',
    owner_id: 'me',
    max_members: 8,
    subnet: '10.20.1.0/24',
    created_at: '2026-12-01T00:00:00Z',
    members,
    ...extra,
  }
}

describe('people', () => {
  it('maps members to the avatars, offline ones included', () => {
    expect(people(room([member('me', true, true), member('duda', false)]))).toEqual([
      { id: 'me', name: 'me', online: true },
      { id: 'duda', name: 'duda', online: false },
    ])
  })
})

describe('roomPresence', () => {
  it('counts the members online, me included, against the limit', () => {
    const r = room([member('me', true, true), member('caio', true), member('rafa', true), member('duda', false)])
    expect(roomPresence(r)).toBe('3 de 8 online')
  })

  it('says nobody is online', () => {
    expect(roomPresence(room([member('me', false, true), member('teo', false)]))).toBe('ninguém online')
  })
})

const connected: Network = { state: 'connected', direct: ['caio'] }
const switchedOff = (id: string): Member => ({ ...member(id, false), switched_off: true })

describe('roomSummary', () => {
  it('names who else is online', () => {
    const r = room([member('me', true, true), member('caio', true), member('rafa', true), member('duda', false)])
    expect(roomSummary(r, 'me')).toEqual({ text: 'caio, rafa online', online: true })
  })

  it('says nobody is online when only I am', () => {
    expect(roomSummary(room([member('me', true, true), member('teo', false)]), 'me')).toEqual({
      text: 'ninguém online',
      online: false,
    })
  })

  it('counts who has the room switched off, never me', () => {
    const r = room([switchedOff('me'), member('caio', true), switchedOff('duda')])
    expect(roomSummary(r, 'me').text).toBe('caio online · 1 desligado')
    expect(roomSummary(room([member('me', true), switchedOff('duda'), switchedOff('teo')]), 'me').text).toBe(
      'ninguém online · 2 desligados',
    )
  })
})

describe('roomHeading', () => {
  it('counts everyone, me included, and the limit', () => {
    const r = room([member('me', true, true), member('caio', true), switchedOff('duda'), member('teo', false)])
    expect(roomHeading(r, 'me', connected)).toBe('2 online · 1 desligado · máx. 8')
  })

  it('leaves me out while this PC is off the rooms network, whatever the server still says', () => {
    const r = room([member('me', true, true), member('caio', true)])
    expect(roomHeading(r, 'me', { state: 'retrying' })).toBe('1 online · máx. 8')
    expect(roomHeading(room([member('me', true, true)]), 'me', { state: 'off' })).toBe('ninguém online · máx. 8')
  })
})

describe('memberStatus', () => {
  it.each([
    ['me', member('me', true), { kind: 'self', text: 'este PC', online: true }],
    ['a member this PC reaches without the server', member('caio', true), { kind: 'direct', text: 'direto', online: true }],
    ['an online member without a direct path', member('rafa', true), { kind: 'relay', text: 'via servidor', online: true }],
    ['a member with the room switched off', switchedOff('caio'), { kind: 'switched_off', text: 'desligado', online: false }],
    ['a member who is not connected', member('caio', false), { kind: 'offline', text: 'offline', online: false }],
  ])('of %s', (_, m, status) => {
    expect(memberStatus(m, 'me', connected)).toEqual(status)
  })

  it('has no path to tell while this PC is off the rooms network', () => {
    const down: Network = { state: 'retrying', direct: ['caio'] }
    expect(memberStatus(member('caio', true), 'me', down)).toEqual({ kind: 'online', text: 'online', online: true })
    expect(memberStatus(member('me', true), 'me', down)).toEqual({ kind: 'offline', text: 'offline', online: false })
  })

  it('is only online or offline from a server without the switched_off field', () => {
    const { switched_off: _, ...old } = member('caio', false)
    expect(memberStatus(old as Member, 'me', connected).kind).toBe('offline')
    expect(roomSummary(room([member('me', true), old as Member]), 'me').text).toBe('ninguém online')
  })
})

describe('shownRoom', () => {
  const list = [room([], { id: 'r1' }), room([], { id: 'r2' })]

  it('is the chosen one', () => {
    expect(shownRoom(list, 'r2')).toBe(list[1])
  })

  it('is the first when none was chosen or the chosen one is gone', () => {
    expect(shownRoom(list, '')).toBe(list[0])
    expect(shownRoom(list, 'gone')).toBe(list[0])
  })

  it('is none without rooms, or before they load', () => {
    expect(shownRoom([], 'r1')).toBeNull()
    expect(shownRoom(null, 'r1')).toBeNull()
  })
})

describe('roomLink and invitationText', () => {
  it('builds the room link on the public pages', () => {
    expect(roomLink('https://vpn.bumaruf.dev', 'K7Q4MX')).toBe('https://vpn.bumaruf.dev/s/K7Q4MX')
  })

  it('has no link without public pages', () => {
    expect(roomLink(undefined, 'K7Q4MX')).toBe('')
  })

  it('invites with the link when there is one', () => {
    expect(invitationText(room([]), 'https://vpn.bumaruf.dev')).toBe(
      'Entra na minha sala "Sexta do Valheim" no Shade: https://vpn.bumaruf.dev/s/K7Q4MX',
    )
  })

  it('invites with the code otherwise', () => {
    expect(invitationText(room([]), undefined)).toBe('Entra na minha sala "Sexta do Valheim" no Shade com o código K7Q-4MX')
  })
})

describe('seats', () => {
  const preview = (members: number, max_members: number): RoomPreview => ({
    name: 'CS de domingo',
    code: 'P2D9XA',
    owner_nickname: 'Rafa',
    members,
    max_members,
  })

  it('counts the free seats', () => {
    expect(seats(preview(3, 5))).toEqual({ text: 'de Rafa · 3 de 5 · 2 vagas', full: false })
  })

  it('says one seat in the singular', () => {
    expect(seats(preview(4, 5))).toEqual({ text: 'de Rafa · 4 de 5 · 1 vaga', full: false })
  })

  it('says a room at its limit is full', () => {
    expect(seats(preview(5, 5))).toEqual({ text: 'de Rafa · 5 de 5 · lotada', full: true })
  })
})

describe('Room', () => {
  it('has the shape of the rooms fixture, which provisiond is checked against', () => {
    expectTypeOf<(typeof roomsFixture.rooms)[number]>().toEqualTypeOf<Room>()
  })
})
