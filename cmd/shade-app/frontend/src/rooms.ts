import type { Member, Network, Room, RoomPreview, State } from './api'
import type { SwitchState } from './components/Switch'
import { showCode } from './format'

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

/** This person's address in the room. */
export function myAddress(room: Room, me: string): string | undefined {
  return room.members.find((m) => m.account_id === me)?.address
}

/** Without the service, nothing on this PC turns on. */
export const serviceDown = (state: State) => state.network.state === 'no_service'

/**
 * What a room's switch shows on this PC: the person's choice, and "on" only once the room's address
 * is on the interface. Without the service nothing is on its way, so it reads as off.
 */
export function roomSwitch(room: Room, state: State): Exclude<SwitchState, 'error'> {
  if (serviceDown(state) || state.rooms_off.includes(room.id)) return 'off'
  const mine = myAddress(room, state.account.id)
  const held = state.network.addresses?.some((a) => a.split('/')[0] === mine)
  return held ? 'on' : 'connecting'
}

const names = new Intl.ListFormat('pt-BR')

/** A room's switch in words, with what the person gets from it now. */
export function roomConnection(room: Room, state: State): { state: ReturnType<typeof roomSwitch>; text: string; detail: string } {
  const me = state.account.id
  const others = room.members.filter((m) => m.account_id !== me && m.online)
  switch (roomSwitch(room, state)) {
    case 'connecting': {
      const { error } = state.network
      const detail = error ? `Tentando de novo: ${error}` : 'Entrando na rede da sala'
      return { state: 'connecting', text: 'Conectando…', detail }
    }
    case 'on': {
      const kinds = others.map((m) => memberStatus(m, me, state.network).kind)
      const direct = kinds.filter((k) => k === 'direct').length
      const relay = kinds.filter((k) => k === 'relay').length
      const reach = joined(direct > 0 ? `direto com ${direct}` : '', relay > 0 ? `via servidor com ${relay}` : '')
      return { state: 'on', text: 'Conectada', detail: reach || 'Ninguém mais online agora' }
    }
    case 'off': {
      const online = others.map((m) => m.nickname)
      return {
        state: 'off',
        text: 'Desligada',
        detail: online.length > 0 ? `Ligue para jogar com ${names.format(online)}` : 'Ninguém para alcançar agora',
      }
    }
  }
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
