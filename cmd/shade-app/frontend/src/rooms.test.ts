import { describe, expect, expectTypeOf, it } from 'vitest'
import roomsFixture from '../../../../testdata/contracts/rooms.json'
import type { Member, Room, RoomPreview } from './api'
import { canLeave, invitationText, memberConnection, roomBadge, roomLink, people, roomMeta, roomPresence, roomReach, seats } from './rooms'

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

describe('roomBadge', () => {
  it('counts who is online out of the members, and the room limit', () => {
    const r = room([member('me', true, true), member('caio', true), member('rafa', true), member('duda', false)])
    expect(roomBadge(r)).toBe('3/4 online · máx. 8')
  })

  it('says zero when nobody is online', () => {
    expect(roomBadge(room([member('me', false, true), member('teo', false)], { max_members: 16 }))).toBe(
      '0/2 online · máx. 16',
    )
  })
})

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

describe('roomMeta', () => {
  it('tells the owner they own the room', () => {
    expect(roomMeta(room([member('me', true, true)]), 'me')).toBe('10.20.1.0/24 · você é o dono · até 8 pessoas')
  })

  it('names the owner to a member', () => {
    const r = room([{ ...member('lia', true, true), nickname: 'Lia' }, member('me', true)], { owner_id: 'lia' })
    expect(roomMeta(r, 'me')).toBe('10.20.1.0/24 · dono: Lia · até 8 pessoas')
  })
})

describe('roomReach', () => {
  it('is empty while I am not online in the room', () => {
    expect(roomReach(room([member('me', false, true), member('duda', true)]), 'me', ['duda'])).toBeNull()
  })

  it('says I am here when I am the only one online', () => {
    expect(roomReach(room([member('me', true, true), member('duda', false)]), 'me', [])).toEqual({
      text: 'você está aqui',
      direct: false,
    })
  })

  it('says I am here while someone online goes via the server', () => {
    const r = room([member('me', true, true), member('caio', true), member('rafa', true)])
    expect(roomReach(r, 'me', ['caio'])).toEqual({ text: 'você está aqui', direct: false })
  })

  it('says the connection is direct when it is with everyone online', () => {
    const r = room([member('me', true, true), member('caio', true), member('rafa', true), member('duda', false)])
    expect(roomReach(r, 'me', ['caio', 'rafa'])).toEqual({ text: 'conexão direta com todos', direct: true })
  })
})

describe('memberConnection', () => {
  it('shows a dash for me', () => {
    expect(memberConnection(member('me', true), 'me', [])).toEqual({ kind: 'self', text: '—' })
  })

  it('shows offline for a member who is not connected', () => {
    expect(memberConnection(member('duda', false), 'me', ['duda'])).toEqual({ kind: 'offline', text: 'offline' })
  })

  it('shows direct for a member this PC reaches without the server', () => {
    expect(memberConnection(member('caio', true), 'me', ['caio'])).toEqual({ kind: 'direct', text: 'direto' })
  })

  it('shows via the server for an online member without a direct path', () => {
    expect(memberConnection(member('rafa', true), 'me', ['caio'])).toEqual({ kind: 'relay', text: 'via servidor' })
  })
})

describe('canLeave', () => {
  it('lets a member leave', () => {
    expect(canLeave(room([member('lia', true, true), member('me', true)], { owner_id: 'lia' }), 'me')).toBe(true)
  })

  it('keeps the owner of a room with others in it from leaving', () => {
    expect(canLeave(room([member('me', true, true), member('caio', true)]), 'me')).toBe(false)
  })

  it('lets an owner alone in the room leave', () => {
    expect(canLeave(room([member('me', true, true)]), 'me')).toBe(true)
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
