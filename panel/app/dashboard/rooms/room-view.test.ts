import { describe, expect, it } from 'vitest'
import type { Room } from '@/lib/rooms'
import { createdOn, findRoom, presence, showCode, sortRooms } from './room-view'

const online = { online: true, switched_off: false }
const switchedOff = { online: false, switched_off: true }
const offline = { online: false, switched_off: false }

type Presence = typeof online

function room(name: string, ...members: Presence[]) {
  return { id: name, name, members } as unknown as Room
}

describe('presence', () => {
  it('counts who is online and who turned the room off', () => {
    expect(presence([online, switchedOff, offline, online, online])).toEqual({
      online: 3,
      text: '3 online · 1 desligado',
    })
    expect(presence([online, switchedOff, switchedOff]).text).toBe('1 online · 2 desligados')
    expect(presence([online, offline]).text).toBe('1 online')
  })

  it('calls a room empty when nobody is on its network, even with members who turned it off', () => {
    expect(presence([offline])).toEqual({ online: 0, text: 'Vazia agora' })
    expect(presence([switchedOff, offline])).toEqual({
      online: 0,
      text: 'Vazia agora · 1 desligado',
    })
  })
})

describe('sortRooms', () => {
  it('puts the rooms someone is in first, then orders by name', () => {
    const rooms = [
      room('Zelda', offline),
      room('Órbita', online),
      room('Aventura', switchedOff),
      room('Pesca', online, online),
    ]
    expect(sortRooms(rooms).map((r) => r.name)).toEqual(['Órbita', 'Pesca', 'Aventura', 'Zelda'])
  })
})

describe('findRoom', () => {
  const rooms = [room('a'), room('b')]

  it('is the room of the address', () => {
    expect(findRoom(rooms, 'b')).toMatchObject({ room: { id: 'b' }, chosen: true })
  })

  it('falls back to the first, without calling it chosen, when none is asked or it was deleted', () => {
    expect(findRoom(rooms, undefined)).toMatchObject({ room: { id: 'a' }, chosen: false })
    expect(findRoom(rooms, 'gone')).toMatchObject({ room: { id: 'a' }, chosen: false })
    expect(findRoom(rooms, ['a', 'b'])).toMatchObject({ room: { id: 'a' }, chosen: false })
  })
})

describe('showCode', () => {
  it('splits the code in two halves, as the app does', () => {
    expect(showCode('K7Q4MX')).toBe('K7Q-4MX')
    expect(showCode('K7Q-4MX')).toBe('K7Q-4MX')
  })
})

describe('createdOn', () => {
  const now = new Date('2026-12-24T12:00:00Z')

  it('is the day in Brazil, with the year only when it is another', () => {
    expect(createdOn('2026-12-16T01:30:00Z', now)).toBe('15/12')
    expect(createdOn('2025-12-16T12:00:00Z', now)).toBe('16/12/2025')
  })
})
