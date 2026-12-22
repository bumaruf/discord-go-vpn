import type { Room } from './api'

/** The number on the rooms tab: rooms where someone besides me is online. */
export function onlineRoomCount(rooms: Room[] | null, me: string): number {
  return (rooms ?? []).filter((r) => r.members.some((m) => m.online && m.account_id !== me)).length
}

/** The count on the rooms tab, in words. */
export function onlineRoomsLabel(count: number): string {
  return count === 1 ? '1 sala com gente online' : `${count} salas com gente online`
}
