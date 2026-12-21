import type { Member, Network, Room, RoomPreview } from './api'
import { showCode } from './format'

const onlineCount = (room: Room) => room.members.filter((m) => m.online).length

/** A room's members as its avatars show them. */
export function people(room: Room): { id: string; name: string; online: boolean }[] {
  return room.members.map((m) => ({ id: m.account_id, name: m.nickname, online: m.online }))
}

/** A room's row on the home screen: "3 de 8 online". */
export function roomPresence(room: Room): string {
  const online = onlineCount(room)
  return online === 0 ? 'ninguém online' : `${online} de ${room.max_members} online`
}

const switchedOffCount = (count: number) => (count === 0 ? '' : `${count} ${count === 1 ? 'desligado' : 'desligados'}`)
const joined = (...parts: string[]) => parts.filter(Boolean).join(' · ')

/** A room's line in the list: who else is online in it, "Lia, Caio online · 1 desligado". */
export function roomSummary(room: Room, me: string): { text: string; online: boolean } {
  const others = room.members.filter((m) => m.account_id !== me)
  const online = others.filter((m) => m.online).map((m) => m.nickname)
  return {
    text: joined(
      online.length > 0 ? `${online.join(', ')} online` : 'ninguém online',
      switchedOffCount(others.filter((m) => m.switched_off).length),
    ),
    online: online.length > 0,
  }
}

type Reach = Pick<Network, 'state' | 'direct'>

/** The line under the room's title: how many are in it now, me included, and its limit. */
export function roomHeading(room: Room, me: string, network: Reach): string {
  const all = room.members.map((m) => memberStatus(m, me, network))
  const online = all.filter((s) => s.online).length
  return joined(
    online > 0 ? `${online} online` : 'ninguém online',
    switchedOffCount(all.filter((s) => s.kind === 'switched_off').length),
    `máx. ${room.max_members}`,
  )
}

export type MemberStatus = {
  kind: 'self' | 'online' | 'direct' | 'relay' | 'switched_off' | 'offline'
  text: string
  online: boolean
}

/**
 * Where a member is and how this PC reaches them: directly or via the server, which only a PC on
 * the rooms network can tell. Of itself the PC knows better than the server, which takes a while
 * to notice a drop.
 */
export function memberStatus(member: Member, me: string, { state, direct = [] }: Reach): MemberStatus {
  const connected = state === 'connected'
  const self = member.account_id === me
  if (member.switched_off) return { kind: 'switched_off', text: 'desligado', online: false }
  if (self ? !connected : !member.online) return { kind: 'offline', text: 'offline', online: false }
  if (self) return { kind: 'self', text: 'este PC', online: true }
  if (!connected) return { kind: 'online', text: 'online', online: true }
  if (direct.includes(member.account_id)) return { kind: 'direct', text: 'direto', online: true }
  return { kind: 'relay', text: 'via servidor', online: true }
}

/** The room on screen: the chosen one, or the first while none is chosen or it is gone. */
export function shownRoom(rooms: Room[] | null, chosen: string): Room | null {
  return rooms?.find((r) => r.id === chosen) ?? rooms?.[0] ?? null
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
