import type { Account, Member, PathKind, Room, State } from './api'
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

/** The line under the room's title: how many are in it now, me included, and its limit. */
export function roomHeading(room: Room, state: State): string {
  const all = memberStatuses(room, state)
  const online = all.filter((s) => s.online).length
  return joined(
    online > 0 ? `${online} online` : 'ninguém online',
    switchedOffCount(all.filter((s) => s.kind === 'switched_off').length),
    `máx. ${room.max_members}`,
  )
}

export type MemberStatus = {
  kind: 'self' | 'online' | PathKind | 'switched_off' | 'offline'
  text: string
  online: boolean
  /** What the path means for the game. */
  help?: string
}

const pathText: Record<PathKind, { text: string; help: string }> = {
  lan: { text: 'rede local', help: 'Vocês estão na mesma rede. É o menor ping possível.' },
  internet: {
    text: 'direto (P2P)',
    help: 'De um PC para o outro pela internet, sem passar pelo servidor. O ping depende só da distância entre vocês.',
  },
  trying: {
    text: 'tentando direto…',
    help: 'Por enquanto passa pelo servidor, e já dá para jogar. O Shade está procurando o caminho direto.',
  },
  server: {
    text: 'pelo servidor',
    help: 'Tudo passa pelo servidor, e o ping fica maior: ainda não deu para ir direto. Se der, o Shade troca sozinho.',
  },
}

/** How many are reached each way, "1 na rede local · 2 direto · 1 pelo servidor"; empty with nobody to reach. */
export function pathMix(statuses: MemberStatus[]): string {
  const count = (text: string, ...kinds: MemberStatus['kind'][]) => {
    const n = statuses.filter((s) => kinds.includes(s.kind)).length
    return n > 0 ? `${n} ${text}` : ''
  }
  return joined(count('na rede local', 'lan'), count('direto', 'internet'), count('pelo servidor', 'server', 'trying'))
}

/** This PC in a room: in it, with it turned off, or not connected; and how it reaches people in any room. */
type Reach = { state: 'on' | 'off' | 'away'; paths?: Record<string, PathKind> }

/**
 * Where a member is and how this PC reaches them, which only a PC with the room on can tell. Of
 * itself the PC knows better than the server, which takes a while to notice.
 */
export function memberStatus(member: Member, me: string, { state, paths = {} }: Reach): MemberStatus {
  const self = member.account_id === me
  if (self ? state === 'off' : member.switched_off) return { kind: 'switched_off', text: 'desligado', online: false }
  if (self ? state !== 'on' : !member.online) return { kind: 'offline', text: 'offline', online: false }
  if (self) return { kind: 'self', text: 'este PC', online: true }
  if (state !== 'on') return { kind: 'online', text: 'online', online: true }
  const kind = paths[member.account_id] ?? 'server'
  return { kind, ...pathText[kind], online: true }
}

/** Every member's status, in the room's order. */
export function memberStatuses(room: Room, state: State): MemberStatus[] {
  const on = roomSwitch(room, state) === 'on'
  // Turned off is not offline, which is having no connection at all.
  const off = turnedOff(room, state) && state.network.state === 'connected'
  const reach: Reach = { state: on ? 'on' : off ? 'off' : 'away', paths: state.network.paths }
  return room.members.map((m) => memberStatus(m, state.account.id, reach))
}

/** This person's address in the room. */
export function myAddress(room: Room, me: string): string | undefined {
  return room.members.find((m) => m.account_id === me)?.address
}

/**
 * Whether this person's room name is someone else's in the room, who arrived first. A room read
 * before the nickname changed says it of the old one.
 */
export const nameTaken = (room: Room, me: Account) =>
  room.members.some((m) => m.account_id === me.id && m.nickname === me.nickname && m.name_taken)

/** Without the service, nothing on this PC turns on. */
export const serviceDown = (state: State) => state.network.state === 'no_service'

/** Whether the person turned the room off on this PC. */
export const turnedOff = (room: Room, state: State) => state.rooms_off.includes(room.id)

export type RoomSwitchState = Exclude<SwitchState, 'error'>

/**
 * What a room's switch shows on this PC: the person's choice, and "on" only once the room's address
 * is on the interface. Without the service nothing is on its way, so it reads as off.
 */
export function roomSwitch(room: Room, state: State): RoomSwitchState {
  if (serviceDown(state) || turnedOff(room, state)) return 'off'
  const mine = myAddress(room, state.account.id)
  const held = state.network.addresses?.some((a) => a.split('/')[0] === mine)
  return held ? 'on' : 'connecting'
}

const names = new Intl.ListFormat('pt-BR')

/** A room's switch in words, with what the person gets from it now. */
export function roomConnection(room: Room, state: State): { state: RoomSwitchState; text: string; detail: string } {
  const me = state.account.id
  const others = room.members.filter((m) => m.account_id !== me && m.online)
  switch (roomSwitch(room, state)) {
    case 'connecting': {
      const { error } = state.network
      const detail = error ? `Tentando de novo: ${error}` : 'Entrando na rede da sala'
      return { state: 'connecting', text: 'Conectando…', detail }
    }
    case 'on': {
      const mix = pathMix(memberStatuses(room, state))
      return { state: 'on', text: 'Conectada', detail: mix || 'Ninguém mais online agora' }
    }
    case 'off': {
      if (serviceDown(state))
        return turnedOff(room, state)
          ? { state: 'off', text: 'Desligada', detail: 'Só liga com o serviço do Shade' }
          : { state: 'off', text: 'Fora do ar', detail: 'Volta junto com o serviço do Shade' }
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
