import type { Account, Discord, Member, Network, Room, State } from '../src/api'
import type { Api } from './board'

// Made-up people, rooms and addresses like the design's.

export const me: Account = { id: 'rafa', email: 'rafa@exemplo.com', nickname: 'Rafa', role: 'user' }

export const discordOff: Discord = {
  phase: 'idle',
  label: 'desligado',
  healthy: false,
  tunneled: false,
  left_in_tunnel: false,
  rtt_ms: 0,
  metered: true,
  down: 0,
  up: 0,
}

export const discordOn: Discord = {
  phase: 'running',
  label: 'conectado',
  healthy: true,
  tunneled: true,
  left_in_tunnel: false,
  since: new Date(Date.now() - 42 * 60_000).toISOString(),
  rtt_ms: 38,
  metered: true,
  down: 150_000,
  up: 42_500,
}

export const roomsUp: Network = { state: 'connected', addresses: ['10.20.3.4/24', '10.20.8.2/24'], paths: { lia: 'lan', duda: 'internet' } }

export const signedIn: State = {
  logged_in: true,
  signing_out: false,
  account: me,
  account_checked: true,
  server: 'https://shade.exemplo.com',
  server_host: 'shade.exemplo.com',
  default_server: 'https://shade.exemplo.com',
  network: roomsUp,
  rooms_off: [],
  discord: discordOn,
  version: 'v2.0.0',
  pages: 'https://shade.exemplo.com',
  host_name: 'rafa.shade',
  service_stopped: false,
  saved_connection_token: false,
  update_channel: 'stable',
  error_reports: 'on',
}

/** Someone who hasn't chosen a nickname, as right after the first sign-in. */
export const nameless: State = { ...signedIn, account: { ...me, nickname: '' }, host_name: undefined }

export const signedOut: State = {
  ...signedIn,
  logged_in: false,
  account: { id: '', email: '', nickname: '', role: '' },
  network: { state: 'off' },
  discord: discordOff,
}

/** A member of a sample room; the account id is the nickname in lower case. */
export function member(nickname: string, address: string, more: Partial<Member> = {}): Member {
  return { account_id: nickname.toLowerCase(), nickname, address, owner: false, online: true, switched_off: false, name_taken: false, ...more }
}

export function room(name: string, code: string, subnet: string, members: Member[], more: Partial<Room> = {}): Room {
  return {
    id: code.toLowerCase(),
    name,
    code,
    owner_id: members.find((m) => m.owner)?.account_id ?? '',
    max_members: 8,
    subnet,
    created_at: '2026-11-06T22:00:00Z',
    members,
    ...more,
  }
}

/** The room with the member's room name being someone else's. */
export const withNameTaken = (r: Room, nickname: string): Room => ({
  ...r,
  members: r.members.map((m) => ({ ...m, name_taken: m.nickname === nickname })),
})

export const rooms: Room[] = [
  room('Sexta do Valheim', 'K7Q4MX', '10.20.3.0/24', [
    member('Rafa', '10.20.3.4'),
    member('Lia', '10.20.3.1', { owner: true }),
    member('Caio', '10.20.3.2'),
    member('Duda', '10.20.3.3', { online: false, switched_off: true }),
  ]),
  room('CS de domingo', 'Q2W7RT', '10.20.8.0/24', [
    member('Rafa', '10.20.8.2', { owner: true }),
    member('Duda', '10.20.8.1'),
    member('Téo', '10.20.8.3', { online: false, switched_off: true }),
    member('Bia', '10.20.8.4', { online: false }),
  ]),
  room('Minecraft da firma', 'H9P3ZD', '10.20.12.0/24', [
    member('Rafa', '10.20.12.3'),
    member('Bia', '10.20.12.1', { owner: true, online: false }),
  ]),
]

/** The Go side of someone signed in, with the rooms above; a board changes only what it shows. */
export const sampleApi: Partial<Api> = {
  state: async () => signedIn,
  rooms: async () => rooms,
  currentShareLink: async () => null,
  takeLink: async () => null,
  reopenedScreen: async () => '',
  setScreen: async () => {},
  setEditing: async () => {},
  autostart: async () => true,
  copyText: async () => true,
  frameless: async () => false,
  minimiseWindow: async () => {},
  closeWindow: async () => {},
  updateNickname: async () => {},
  roomName: async (nickname) => {
    const label = nickname.trim().toLowerCase().normalize('NFD').replace(/[^a-z0-9 ]/g, '').replaceAll(' ', '-')
    return label && `${label}.shade`
  },
}
