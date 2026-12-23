import { describe, expect, expectTypeOf, it } from 'vitest'
import roomsFixture from '../../../../testdata/contracts/rooms.json'
import type { Member, Network, Room, State } from './api'
import { signedIn } from '../dev/samples'
import { invitationText, memberStatus, memberStatuses, roomConnection, roomHeading, roomLink, roomSummary, roomSwitch, shownRoom } from './rooms'

function member(account_id: string, online: boolean, owner = false): Member {
  return { account_id, nickname: account_id, address: '10.20.1.1', owner, online, switched_off: false, name_taken: false }
}

function room(members: Member[], extra: Partial<Room> = {}): Room {
  return {
    id: 'r1',
    name: 'Sexta do Valheim',
    code: 'K7Q4MX',
    owner_id: 'me',
    max_members: 8,
    subnet: '10.20.1.0/24',
    created_at: '2026-12-01T00:00:00Z',
    members,
    ...extra,
  }
}

const switchedOff = (id: string): Member => ({ ...member(id, false), switched_off: true })

describe('roomSummary', () => {
  it('names who else is online', () => {
    const r = room([member('me', true, true), member('caio', true), member('rafa', true), member('duda', false)])
    expect(roomSummary(r, 'me')).toEqual({ text: 'caio, rafa online', online: true })
  })

  it('says nobody is online when only I am', () => {
    expect(roomSummary(room([member('me', true, true), member('teo', false)]), 'me')).toEqual({
      text: 'ninguém online',
      online: false,
    })
  })

  it('counts who has the room switched off, never me', () => {
    const r = room([switchedOff('me'), member('caio', true), switchedOff('duda')])
    expect(roomSummary(r, 'me').text).toBe('caio online · 1 desligado')
    expect(roomSummary(room([member('me', true), switchedOff('duda'), switchedOff('teo')]), 'me').text).toBe(
      'ninguém online · 2 desligados',
    )
  })
})

/** The state of a PC signed in as "me". */
const at = (network: Network, rooms_off: string[] = []): State => ({
  ...signedIn,
  account: { ...signedIn.account, id: 'me' },
  network,
  rooms_off,
})
/** On the rooms network, with this room's address. */
const connected: Network = { state: 'connected', addresses: ['10.20.1.1/24'], paths: { caio: 'lan' } }

describe('roomHeading', () => {
  it('counts everyone, me included, and the limit', () => {
    const r = room([member('me', true, true), member('caio', true), switchedOff('duda'), member('teo', false)])
    expect(roomHeading(r, at(connected))).toBe('2 online · 1 desligado · máx. 8')
  })

  it('leaves me out while this PC is off the rooms network, whatever the server still says', () => {
    const r = room([member('me', true, true), member('caio', true)])
    expect(roomHeading(r, at({ state: 'retrying' }))).toBe('1 online · máx. 8')
    expect(roomHeading(room([member('me', true, true)]), at({ state: 'off' }))).toBe('ninguém online · máx. 8')
  })

  it('counts me as switched off with the room off here, before the server says so', () => {
    const r = room([member('me', true, true), member('caio', true), switchedOff('duda')])
    expect(roomHeading(r, at(connected, ['r1']))).toBe('1 online · 2 desligados · máx. 8')
  })
})

describe('memberStatuses', () => {
  const r = room([member('me', true, true), member('caio', true)])

  it('has me switched off only by my own choice, with this PC connected', () => {
    const mine = (network: Network, off: string[] = []) => memberStatuses(r, at(network, off))[0].text
    expect(mine(connected)).toBe('este PC')
    expect(mine(connected, ['r1'])).toBe('desligado')
    expect(mine({ state: 'connecting' })).toBe('offline')
    expect(mine({ state: 'no_service' })).toBe('offline')
    expect(mine({ state: 'no_service' }, ['r1'])).toBe('offline')
    expect(mine({ state: 'retrying' }, ['r1'])).toBe('offline')
  })
})

describe('memberStatus', () => {
  it.each([
    ['me', member('me', true), { kind: 'self', text: 'este PC', online: true }],
    ['me, just turned on, before the server says so', switchedOff('me'), { kind: 'self', text: 'este PC', online: true }],
    ['a member on the same network', member('caio', true), { kind: 'lan', text: 'rede local', online: true }],
    ['a member reached over the internet', member('lia', true), { kind: 'internet', text: 'direto (P2P)', online: true }],
    ['a member whose direct path is still looked for', member('gui', true), { kind: 'trying', text: 'tentando direto…', online: true }],
    ['a member no direct path leads to', member('teo', true), { kind: 'server', text: 'pelo servidor', online: true }],
    ['a member the service says nothing of', member('rafa', true), { kind: 'server', text: 'pelo servidor', online: true }],
    ['a member with the room switched off', switchedOff('caio'), { kind: 'switched_off', text: 'desligado', online: false }],
    ['a member who is not connected', member('caio', false), { kind: 'offline', text: 'offline', online: false }],
  ])('of %s', (_, m, status) => {
    expect(memberStatus(m, 'me', { state: 'on', paths: { caio: 'lan', lia: 'internet', gui: 'trying', teo: 'server' } })).toMatchObject(status)
  })

  // caio is still reached directly in another room.
  it.each([
    ['me, whatever the server still says', member('me', true), { kind: 'switched_off', text: 'desligado', online: false }],
    ['an online member, with no path to tell', member('caio', true), { kind: 'online', text: 'online', online: true }],
    ['a member who switched it off too', switchedOff('caio'), { kind: 'switched_off', text: 'desligado', online: false }],
    ['a member who is not connected', member('caio', false), { kind: 'offline', text: 'offline', online: false }],
  ])('with the room off here, of %s', (_, m, status) => {
    expect(memberStatus(m, 'me', { state: 'off', paths: { caio: 'lan' } })).toEqual(status)
  })

  it('has no path to tell while this PC is not connected to the room', () => {
    const away = { state: 'away' as const, paths: { caio: 'lan' as const } }
    expect(memberStatus(member('caio', true), 'me', away)).toEqual({ kind: 'online', text: 'online', online: true })
    expect(memberStatus(member('me', true), 'me', away)).toEqual({ kind: 'offline', text: 'offline', online: false })
  })

  it('is only online or offline from a server without the switched_off field', () => {
    const { switched_off: _, ...old } = member('caio', false)
    expect(memberStatus(old as Member, 'me', { state: 'on' }).kind).toBe('offline')
    expect(roomSummary(room([member('me', true), old as Member]), 'me').text).toBe('ninguém online')
  })
})

describe('shownRoom', () => {
  const list = [room([], { id: 'r1' }), room([], { id: 'r2' })]

  it('is the chosen one', () => {
    expect(shownRoom(list, 'r2')).toBe(list[1])
  })

  it('is the first when none was chosen or the chosen one is gone', () => {
    expect(shownRoom(list, '')).toBe(list[0])
    expect(shownRoom(list, 'gone')).toBe(list[0])
  })

  it('is none without rooms, or before they load', () => {
    expect(shownRoom([], 'r1')).toBeNull()
    expect(shownRoom(null, 'r1')).toBeNull()
  })
})

describe('roomLink and invitationText', () => {
  it('builds the room link on the public pages', () => {
    expect(roomLink('https://vpn.bumaruf.dev', 'K7Q4MX')).toBe('https://vpn.bumaruf.dev/s/K7Q4MX')
  })

  it('has no link without public pages', () => {
    expect(roomLink(undefined, 'K7Q4MX')).toBe('')
  })

  it('invites with the link when there is one', () => {
    expect(invitationText(room([]), 'https://vpn.bumaruf.dev')).toBe(
      'Entra na minha sala "Sexta do Valheim" no Shade: https://vpn.bumaruf.dev/s/K7Q4MX',
    )
  })

  it('invites with the code otherwise', () => {
    expect(invitationText(room([]), undefined)).toBe('Entra na minha sala "Sexta do Valheim" no Shade com o código K7Q-4MX')
  })
})

describe('Room', () => {
  it('has the shape of the rooms fixture, which provisiond is checked against', () => {
    expectTypeOf<(typeof roomsFixture.rooms)[number]>().toEqualTypeOf<Room>()
  })
})

describe('a room on this PC', () => {
  const mine = room([
    { ...member('me', true, true), address: '10.20.1.7' },
    member('caio', true),
    member('rafa', true),
    switchedOff('duda'),
  ])
  const inRoom = ['10.20.1.7/24']
  const elsewhere = ['10.20.9.7/24', '10.20.1.70/24']

  // The table of the switches' spec (#156), and the service that isn't there to connect anything.
  it.each<[string, string[], Network, string]>([
    ['off, with its address still there', ['r1'], { state: 'connected', addresses: inRoom }, 'off'],
    ['off, with the network down', ['r1'], { state: 'connecting' }, 'off'],
    ['on, with its address', [], { state: 'connected', addresses: inRoom }, 'on'],
    ['on, with only other addresses', [], { state: 'connected', addresses: elsewhere }, 'connecting'],
    ['on, with the network on its way', [], { state: 'connecting' }, 'connecting'],
    ['on, with the network dropped', [], { state: 'retrying' }, 'connecting'],
    ['on, with the network down', [], { state: 'off' }, 'connecting'],
    ['on, without the service', [], { state: 'no_service' }, 'off'],
    ['on, with another room off', ['r2'], { state: 'connected', addresses: inRoom }, 'on'],
  ])('%s', (_, off, network, want) => {
    expect(roomSwitch(mine, at(network, off))).toBe(want)
  })

  it('says how it reaches who is online', () => {
    const connected = { state: 'connected', addresses: inRoom } as const satisfies Partial<Network>
    expect(roomConnection(mine, at({ ...connected, paths: { caio: 'lan', rafa: 'trying' } }))).toEqual({
      state: 'on',
      text: 'Conectada',
      detail: '1 na rede local · 1 pelo servidor',
    })
    expect(roomConnection(mine, at({ ...connected, paths: { caio: 'internet', rafa: 'internet' } })).detail).toBe('2 direto')
    const alone = room([{ ...member('me', true, true), address: '10.20.1.7' }, member('teo', false)])
    expect(roomConnection(alone, at(connected)).detail).toBe('Ninguém mais online agora')
  })

  it('says what it is waiting for', () => {
    expect(roomConnection(mine, at({ state: 'connecting' }))).toEqual({
      state: 'connecting',
      text: 'Conectando…',
      detail: 'Entrando na rede da sala',
    })
  })

  it('says why it is taking long, also while it tries again', () => {
    for (const network of ['retrying', 'connecting'] as const)
      expect(roomConnection(mine, at({ state: network, error: 'o servidor não respondeu' })).detail).toBe(
        'Tentando de novo: o servidor não respondeu',
      )
  })

  it('without the service, says so and asks for no click', () => {
    const down = { state: 'no_service' } as const
    expect(roomConnection(mine, at(down))).toEqual({ state: 'off', text: 'Fora do ar', detail: 'Volta junto com o serviço do Shade' })
    expect(roomConnection(mine, at(down, ['r1']))).toEqual({
      state: 'off',
      text: 'Desligada',
      detail: 'Só liga com o serviço do Shade',
    })
  })

  it('off, says who is there to play with', () => {
    const off = at({ state: 'connected' }, ['r1'])
    expect(roomConnection(mine, off)).toEqual({ state: 'off', text: 'Desligada', detail: 'Ligue para jogar com caio e rafa' })
    expect(roomConnection(room([member('me', false, true), switchedOff('duda')]), off).detail).toBe('Ninguém para alcançar agora')
  })
})
