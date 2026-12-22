import type { Room } from './api'

export function othersOnline(room: Room, me: string): boolean {
  return room.members.some((m) => m.online && m.account_id !== me)
}

/** The number on the rooms tab: rooms where someone besides me is online. */
export function onlineRoomCount(rooms: Room[] | null, me: string): number {
  return (rooms ?? []).filter((r) => othersOnline(r, me)).length
}

/** The count on the rooms tab, in words. */
export function onlineRoomsLabel(count: number): string {
  return count === 1 ? '1 sala com gente online' : `${count} salas com gente online`
}
