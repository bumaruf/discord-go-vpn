import type { Room, RoomEvent, State } from './api'

export type Tone = 'success' | 'warning' | 'muted' | 'destructive'

export type Pill = { tone: Tone; text: string; live: boolean }

/** The header's pill: the Discord tunnel as the tabs show it everywhere. */
export function tunnelPill(state: State): Pill {
  if (state.network.state === 'no_service') return { tone: 'destructive', text: 'Serviço fora do ar', live: false }
  const d = state.discord
  if (d.phase === 'idle') return { tone: 'muted', text: 'Túnel desligado', live: false }
  if (d.healthy && d.tunneled) return { tone: 'success', text: 'Discord no túnel', live: true }
  return { tone: 'warning', text: d.label.charAt(0).toUpperCase() + d.label.slice(1), live: false }
}

function othersOnline(room: Room, me: string): boolean {
  return room.members.some((m) => m.online && m.account_id !== me)
}

/** The number on the rooms tab: rooms where someone besides me is online. */
export function liveRoomCount(rooms: Room[] | null, me: string): number {
  return (rooms ?? []).filter((r) => othersOnline(r, me)).length
}

/** How many rooms and events the home screen has room for. */
const homeLimit = 3

/** The rooms on the home screen: the ones with someone else online first. */
export function homeRooms(rooms: Room[] | null, me: string): Room[] {
  const all = rooms ?? []
  const live = all.filter((r) => othersOnline(r, me))
  const quiet = all.filter((r) => !othersOnline(r, me))
  return [...live, ...quiet].slice(0, homeLimit)
}

/** The newest activity, for the home screen. */
export function recentActivity(events: RoomEvent[]): RoomEvent[] {
  return [...events].sort((a, b) => Date.parse(b.at) - Date.parse(a.at)).slice(0, homeLimit)
}
