import { describe, expect, it } from 'vitest'
import type { Account } from './accounts'
import { accountSummary, accountViews, type AccountDirectory } from './account-view'
import type { Device } from './devices'
import type { LivePeer } from './live-snapshot'
import type { Room } from './rooms'

const account = (change: Partial<Account> = {}): Account => ({
  id: 'a1',
  email: 'caio@exemplo.com',
  nickname: 'Caio',
  role: 'user',
  suspended: false,
  inviteId: null,
  createdAt: new Date('2026-12-14T00:00:00Z'),
  roomsOnline: false,
  ...change,
})

const device = (change: Partial<Device> = {}): Device => ({
  id: 'd1',
  accountId: 'a1',
  name: 'caio-pc',
  firstSeenAt: '2026-12-14T00:00:00Z',
  lastSeenAt: '2026-12-20T00:00:00Z',
  accessCount: 1,
  ...change,
})

const peer = (change: Partial<LivePeer> = {}): LivePeer => ({
  id: 'l1',
  account_id: 'a1',
  device_id: 'd1',
  label: 'caio-pc',
  key: 'k',
  ip: '10.9.0.12',
  origin: '203.0.x.x',
  down_bps: 0,
  up_bps: 0,
  rx_bytes: 0,
  tx_bytes: 0,
  online: true,
  last_handshake: '2026-12-24T12:00:00Z',
  ...change,
})

const room = (id: string, online: boolean, switchedOff = false): Room => ({
  id,
  name: id,
  code: 'K7Q4MX',
  owner_id: 'a1',
  max_members: 8,
  subnet: '10.20.3.0/24',
  created_at: '2026-12-15T00:00:00Z',
  members: [
    {
      account_id: 'a1',
      nickname: 'Caio',
      address: '10.20.3.2',
      owner: true,
      online,
      switched_off: switchedOff,
      name_taken: false,
    },
  ],
})

const view = (directory: Partial<AccountDirectory>, peers: LivePeer[] = []) =>
  accountViews({ accounts: [account()], devices: [], rooms: [], ...directory }, peers)[0]

describe('accountViews', () => {
  it('gathers what belongs to the account, and nothing else', () => {
    const caio = view({
      devices: [device(), device({ id: 'd2', accountId: 'other' })],
      rooms: [room('valheim', true), { ...room('cs', true), members: [] }],
    })
    expect(caio.devices.map((d) => d.id)).toEqual(['d1'])
    expect(caio.rooms.map((r) => r.room.id)).toEqual(['valheim'])
  })

  it('is connected through the Discord tunnel alone, and through the rooms alone', () => {
    expect(view({ devices: [device()] }, [peer()]).connected).toBe(true)
    expect(view({ accounts: [account({ roomsOnline: true })] }).connected).toBe(true)
    expect(view({ devices: [device()] }).connected).toBe(false)
    expect(view({ devices: [device()] }, [peer({ online: false })]).connected).toBe(false)
  })

  it('lists the devices on the tunnel first, then the last seen', () => {
    const caio = view(
      {
        devices: [
          device({ id: 'old', lastSeenAt: '2026-12-01T00:00:00Z' }),
          device({ id: 'recent', lastSeenAt: '2026-12-22T00:00:00Z' }),
          device(),
        ],
      },
      [peer({ last_handshake: undefined })],
    )
    expect(caio.devices.map((d) => d.id)).toEqual(['d1', 'recent', 'old'])
  })

  it('says why an account cannot connect', () => {
    const blocked = device({ blockedAt: '2026-12-24T11:08:00Z' })
    const free = device({ id: 'd2' })
    expect(view({}).problem).toBeNull()
    expect(view({ devices: [blocked] }).problem).toBe('all-blocked')
    expect(view({ devices: [blocked, free] }).problem).toBe('some-blocked')
    expect(view({ accounts: [account({ suspended: true })], devices: [blocked] }).problem).toBe(
      'suspended',
    )
  })

  it('was last seen when its latest device was, and never without one', () => {
    const devices = [device(), device({ id: 'd2', lastSeenAt: '2026-12-23T00:00:00Z' })]
    expect(view({ devices }).lastSeenAt).toBe('2026-12-23T00:00:00Z')
    expect(view({}).lastSeenAt).toBeUndefined()
  })

  it('still reads the accounts of a server without rooms', () => {
    expect(view({ rooms: null }).rooms).toEqual([])
  })
})

describe('accountSummary', () => {
  const online = { accounts: [account({ roomsOnline: true })], devices: [device()] }

  it.each([
    ['nothing on', view({ devices: [device()] }), 'Desconectada'],
    ['suspended', view({ accounts: [account({ suspended: true })] }), 'Suspensa'],
    ['blocked', view({ devices: [device({ blockedAt: 'x' })] }), 'Não consegue conectar'],
    ['Discord', view({ devices: [device()] }, [peer()]), 'Discord'],
    ['rooms off', view({ ...online, rooms: [room('a', false, true)] }), 'Salas desligadas'],
    ['one room', view({ ...online, rooms: [room('a', true)] }), '1 sala'],
    [
      'both',
      view({ ...online, rooms: [room('a', true), room('b', true)] }, [peer()]),
      'Discord e 2 salas',
    ],
  ])('sums up an account with %s', (_, account, summary) => {
    expect(accountSummary(account)).toBe(summary)
  })
})
