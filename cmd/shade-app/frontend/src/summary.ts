import type { Discord, Room, RoomEvent, State } from './api'
import type { Tone } from './components/ui'

export type Pill = { tone: Tone; text: string; live: boolean }

/** The service's word for the tunnel's state, as a person reads it: "Reconectando". */
export function discordLabel(d: Discord): string {
  return d.label.charAt(0).toUpperCase() + d.label.slice(1)
}

export function tunnelUp(d: Discord): boolean {
  return d.healthy && d.tunneled
}

/** The header's pill: the Discord tunnel as the tabs show it everywhere. */
export function tunnelPill(state: State): Pill {
  if (state.network.state === 'no_service') return { tone: 'destructive', text: 'Serviço fora do ar', live: false }
  const d = state.discord
  if (d.phase === 'idle') return { tone: 'muted', text: 'Túnel desligado', live: false }
  if (tunnelUp(d)) return { tone: 'success', text: 'Discord no túnel', live: true }
  return { tone: 'warning', text: discordLabel(d), live: false }
}

function othersOnline(room: Room, me: string): boolean {
  return room.members.some((m) => m.online && m.account_id !== me)
}

/** The number on the rooms tab: rooms where someone besides me is online. */
export function onlineRoomCount(rooms: Room[] | null, me: string): number {
  return (rooms ?? []).filter((r) => othersOnline(r, me)).length
}

const homeLimit = 3

/** The rooms on the home screen: the ones with someone else online first. */
export function homeRooms(rooms: Room[] | null, me: string): Room[] {
  const all = rooms ?? []
  const online = all.filter((r) => othersOnline(r, me))
  const quiet = all.filter((r) => !othersOnline(r, me))
  return [...online, ...quiet].slice(0, homeLimit)
}

export function recentActivity(events: RoomEvent[]): RoomEvent[] {
  return [...events].sort((a, b) => Date.parse(b.at) - Date.parse(a.at)).slice(0, homeLimit)
}
