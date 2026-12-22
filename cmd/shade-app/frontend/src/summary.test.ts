import { describe, expect, it } from 'vitest'
import type { Room } from './api'
import { onlineRoomCount, onlineRoomsLabel } from './summary'

/** A room where each name is a member, online when it starts with "+". */
function room(id: string, ...members: string[]): Room {
  return {
    id,
    name: id,
    code: 'K7Q4MX',
    owner_id: 'me',
    max_members: 8,
    subnet: '10.20.1.0/24',
    created_at: '2026-12-01T12:00:00Z',
    members: members.map((m, i) => ({
      account_id: m.replace('+', ''),
      nickname: m.replace('+', ''),
      address: `10.20.1.${i + 1}`,
      owner: i === 0,
      online: m.startsWith('+'),
      switched_off: false,
      name_taken: false,
    })),
  }
}

describe('onlineRoomCount', () => {
  it('counts the rooms where someone besides me is online', () => {
    const rooms = [room('a', '+me', '+caio'), room('b', '+me', 'rafa'), room('c', 'me', '+duda'), room('d', 'me')]
    expect(onlineRoomCount(rooms, 'me')).toBe(2)
  })

  it('is zero with no rooms, or before they load', () => {
    expect(onlineRoomCount([], 'me')).toBe(0)
    expect(onlineRoomCount(null, 'me')).toBe(0)
  })
})

describe('onlineRoomsLabel', () => {
  it('says the count of the rooms tab in words', () => {
    expect(onlineRoomsLabel(1)).toBe('1 sala com gente online')
    expect(onlineRoomsLabel(2)).toBe('2 salas com gente online')
  })
})
