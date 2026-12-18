import type { Member, Room, RoomPreview } from './api'
import { showCode } from './format'

const onlineCount = (room: Room) => room.members.filter((m) => m.online).length

/** The badge on a room's card: "3/4 online · máx. 8". */
export function roomBadge(room: Room): string {
  return `${onlineCount(room)}/${room.members.length} online · máx. ${room.max_members}`
}

/** A room's members as its avatars show them. */
export function people(room: Room): { id: string; name: string; online: boolean }[] {
  return room.members.map((m) => ({ id: m.account_id, name: m.nickname, online: m.online }))
}

/** A room's row on the home screen: "3 de 8 online". */
export function roomPresence(room: Room): string {
  const online = onlineCount(room)
  return online === 0 ? 'ninguém online' : `${online} de ${room.max_members} online`
}

/** The line under the room's title: its subnet, who owns it and its limit. */
export function roomMeta(room: Room, me: string): string {
  const owner =
    room.owner_id === me ? 'você é o dono' : `dono: ${room.members.find((m) => m.owner)?.nickname ?? '—'}`
  return `${room.subnet} · ${owner} · até ${room.max_members} pessoas`
}

/** Whether I am online in the room and reach everyone else online in it directly. */
export function roomReach(room: Room, me: string, direct: string[]): { text: string; direct: boolean } | null {
  const online = room.members.filter((m) => m.online)
  if (!online.some((m) => m.account_id === me)) return null
  const others = online.filter((m) => m.account_id !== me)
  if (others.length > 0 && others.every((m) => direct.includes(m.account_id)))
    return { text: 'conexão direta com todos', direct: true }
  return { text: 'você está aqui', direct: false }
}

export type Connection = { kind: 'self' | 'offline' | 'direct' | 'relay'; text: string }

/** How this PC reaches a member: directly, or via the server (the relay). */
export function memberConnection(member: Member, me: string, direct: string[]): Connection {
  if (member.account_id === me) return { kind: 'self', text: '—' }
  if (!member.online) return { kind: 'offline', text: 'offline' }
  if (direct.includes(member.account_id)) return { kind: 'direct', text: 'direto' }
  return { kind: 'relay', text: 'via servidor' }
}

/** Owners delete the room; leaving is for everyone else, or an owner alone in it. */
export function canLeave(room: Room, me: string): boolean {
  return room.owner_id !== me || room.members.length === 1
}

/** The room link on the public pages, or nothing when the server has none. */
export function roomLink(pages: string | undefined, code: string): string {
  return pages ? `${pages}/s/${encodeURIComponent(code)}` : ''
}

/** The invitation the app copies: the room link, or the code without one. */
export function invitationText(room: Pick<Room, 'name' | 'code'>, pages: string | undefined): string {
  const link = roomLink(pages, room.code)
  return link
    ? `Entra na minha sala "${room.name}" no Shade: ${link}`
    : `Entra na minha sala "${room.name}" no Shade com o código ${showCode(room.code)}`
}

/** Who owns a previewed room and how many seats it has left. */
export function seats(preview: RoomPreview): { text: string; full: boolean } {
  const free = preview.max_members - preview.members
  const full = free <= 0
  const left = full ? 'lotada' : `${free} vaga${free === 1 ? '' : 's'}`
  return { text: `de ${preview.owner_nickname} · ${preview.members} de ${preview.max_members} · ${left}`, full }
}
