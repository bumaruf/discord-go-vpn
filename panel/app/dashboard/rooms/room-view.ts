import type { Room } from '@/lib/rooms'
import { memberStatus } from './member-status'

export interface Presence {
  online: number
  text: string
}

/** Who is on a room's network now, in the words of the list. */
export function presence(
  members: Pick<Room['members'][number], 'online' | 'switched_off'>[],
): Presence {
  const count = Map.groupBy(members, memberStatus)
  const online = count.get('online')?.length ?? 0
  const switchedOff = count.get('switched_off')?.length ?? 0
  const texts = [online > 0 ? `${online} online` : 'Vazia agora']
  if (switchedOff > 0)
    texts.push(`${switchedOff} ${switchedOff === 1 ? 'desligado' : 'desligados'}`)
  return { online, text: texts.join(' · ') }
}

/** The rooms someone is in first, then by name. */
export function sortRooms(rooms: Room[]): Room[] {
  const isEmpty = (room: Room) => Number(presence(room.members).online === 0)
  return [...rooms].sort((a, b) => isEmpty(a) - isEmpty(b) || a.name.localeCompare(b.name, 'pt-BR'))
}

/** The room of the address, or the first. A phone shows a room only when it was `chosen`. */
export function findRoom(
  rooms: Room[],
  id: string | string[] | undefined,
): { room: Room | undefined; chosen: boolean } {
  const room = rooms.find((r) => r.id === id)
  return { room: room ?? rooms[0], chosen: room !== undefined }
}

/** K7Q-4MX, as the app shows it (cmd/shade-app/frontend/src/format.ts). */
export function showCode(code: string): string {
  const clean = code.toUpperCase().replace(/[^A-Z0-9]/g, '')
  return clean.length > 3 ? `${clean.slice(0, 3)}-${clean.slice(3)}` : clean
}

// The Worker's clock is in UTC, where a room made at night would show the next day.
const createdDay = new Intl.DateTimeFormat('pt-BR', {
  day: '2-digit',
  month: '2-digit',
  year: 'numeric',
  timeZone: 'America/Sao_Paulo',
})

export function createdOn(iso: string, now = new Date()): string {
  const day = createdDay.format(new Date(iso))
  const thisYear = createdDay.format(now).slice(-5)
  return day.endsWith(thisYear) ? day.slice(0, -thisYear.length) : day
}
