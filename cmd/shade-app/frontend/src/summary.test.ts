import { describe, expect, it } from 'vitest'
import type { Discord, NetworkState, Room, RoomEvent, State } from './api'
import { homeRooms, onlineRoomCount, onlineRoomsLabel, recentActivity, tunnelPill } from './summary'

function state(discord: Partial<Discord> = {}, network: NetworkState = 'connected'): State {
  return {
    logged_in: true,
    account: { id: 'me', email: 'lia@exemplo.com', nickname: 'Lia', role: 'user' },
    server: 'vpn-api.bumaruf.dev',
    default_server: 'vpn-api.bumaruf.dev',
    network: { state: network },
    discord: {
      phase: 'idle',
      label: 'desligado',
      healthy: false,
      tunneled: false,
      rtt_ms: 0,
      metered: false,
      down: 0,
      up: 0,
      ...discord,
    },
    version: 'dev',
    service_stopped: false,
    saved_connection_token: false,
  }
}

describe('tunnelPill', () => {
  it('is green and live while Discord runs inside a healthy tunnel', () => {
    expect(tunnelPill(state({ phase: 'running', label: 'conectado', healthy: true, tunneled: true }))).toEqual({
      tone: 'success',
      text: 'Discord no túnel',
      live: true,
    })
  })

  it('is grey while the tunnel is off', () => {
    expect(tunnelPill(state())).toEqual({ tone: 'muted', text: 'Túnel desligado', live: false })
  })

  it.each([
    [{ phase: 'starting', label: 'subindo' }, 'Subindo'],
    [{ phase: 'running', label: 'reconectando' }, 'Reconectando'],
    [{ phase: 'running', label: 'sem túnel' }, 'Sem túnel'],
    [{ phase: 'running', label: 'conectado', healthy: true, tunneled: false }, 'Conectado'],
  ] as const)('is amber with the service label while not up (%o)', (discord, text) => {
    expect(tunnelPill(state(discord))).toEqual({ tone: 'warning', text, live: false })
  })

  it.each([{}, { phase: 'running', label: 'conectado', healthy: true, tunneled: true }] as const)(
    'is red when the service is missing, whatever the last tunnel reading says (%o)',
    (discord) => {
      expect(tunnelPill(state(discord, 'no_service'))).toEqual({
        tone: 'destructive',
        text: 'Serviço fora do ar',
        live: false,
      })
    },
  )

  it.each(['off', 'connecting', 'retrying', 'unavailable'] as const)(
    'follows only the tunnel while the room network is %s',
    (network) => {
      const up = { phase: 'running', label: 'conectado', healthy: true, tunneled: true } as const
      expect(tunnelPill(state(up, network)).tone).toBe('success')
      expect(tunnelPill(state({}, network)).tone).toBe('muted')
    },
  )
})

/** A room where each name is a member, online when it starts with "+". */
function room(id: string, ...members: string[]): Room {
  return {
    id,
    name: id,
    code: 'K7Q4MX',
    owner_id: 'me',
    max_members: 8,
    subnet: '10.20.1.0/24',
    created_at: '2026-12-01T12:00:00Z',
    members: members.map((m, i) => ({
      account_id: m.replace('+', ''),
      nickname: m.replace('+', ''),
      address: `10.20.1.${i + 1}`,
      owner: i === 0,
      online: m.startsWith('+'),
      switched_off: false,
    })),
  }
}

describe('onlineRoomCount', () => {
  it('counts the rooms where someone besides me is online', () => {
    const rooms = [room('a', '+me', '+caio'), room('b', '+me', 'rafa'), room('c', 'me', '+duda'), room('d', 'me')]
    expect(onlineRoomCount(rooms, 'me')).toBe(2)
  })

  it('is zero with no rooms, or before they load', () => {
    expect(onlineRoomCount([], 'me')).toBe(0)
    expect(onlineRoomCount(null, 'me')).toBe(0)
  })
})

describe('onlineRoomsLabel', () => {
  it('says the count of the rooms tab in words', () => {
    expect(onlineRoomsLabel(1)).toBe('1 sala com gente online')
    expect(onlineRoomsLabel(2)).toBe('2 salas com gente online')
  })
})

describe('homeRooms', () => {
  it('shows exactly three rooms as they are', () => {
    const rooms = [room('a', 'me'), room('b', 'me'), room('c', 'me')]
    expect(homeRooms(rooms, 'me').map((r) => r.id)).toEqual(['a', 'b', 'c'])
  })

  it('shows every room when there are fewer than three, the online one first', () => {
    const rooms = [room('a', 'me'), room('b', 'me', '+caio')]
    expect(homeRooms(rooms, 'me').map((r) => r.id)).toEqual(['b', 'a'])
  })

  it('keeps three, the ones with someone else online first, each group in the server order', () => {
    const rooms = [
      room('quiet1', 'me'),
      room('live1', 'me', '+caio'),
      room('quiet2', '+me'),
      room('live2', 'me', '+rafa'),
      room('quiet3', 'me'),
    ]
    expect(homeRooms(rooms, 'me').map((r) => r.id)).toEqual(['live1', 'live2', 'quiet1'])
  })

  it('is empty with no rooms, or before they load', () => {
    expect(homeRooms([], 'me')).toEqual([])
    expect(homeRooms(null, 'me')).toEqual([])
  })
})

function event(id: string, at: string): RoomEvent {
  return { id, room_id: 'r', room_name: 'Sala', kind: 'joined', actor_id: 'caio', actor_nickname: 'Caio', at }
}

describe('recentActivity', () => {
  it('keeps the three newest, newest first', () => {
    const events = [
      event('mon', '2026-12-14T10:00:00Z'),
      event('thu', '2026-12-17T10:00:00Z'),
      event('tue', '2026-12-15T10:00:00Z'),
      event('wed', '2026-12-16T10:00:00Z'),
    ]
    expect(recentActivity(events).map((e) => e.id)).toEqual(['thu', 'wed', 'tue'])
  })

  it('keeps exactly three, newest first', () => {
    const events = [event('a', '2026-12-14T10:00:00Z'), event('c', '2026-12-16T10:00:00Z'), event('b', '2026-12-15T10:00:00Z')]
    expect(recentActivity(events).map((e) => e.id)).toEqual(['c', 'b', 'a'])
  })

  it('keeps all of fewer than three, and none of none', () => {
    expect(recentActivity([event('a', '2026-12-14T10:00:00Z')]).map((e) => e.id)).toEqual(['a'])
    expect(recentActivity([])).toEqual([])
  })
})
