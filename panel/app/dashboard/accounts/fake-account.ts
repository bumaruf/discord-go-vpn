import type { AccountView } from '@/lib/account-view'
import type { ListedDevice } from '@/lib/listed-devices'
import type { LivePeer } from '@/lib/live-snapshot'

export function listedDevice(name: string, change: Partial<ListedDevice> = {}): ListedDevice {
  return { id: name, deviceId: name, accountId: 'a1', name, osUser: 'gabi', ...change }
}

export function onlinePeer(): LivePeer {
  return {
    id: 'lease',
    account_id: 'a1',
    label: 'pc',
    key: 'k',
    ip: '10.9.0.12',
    origin: '203.0.x.x',
    down_bps: 0,
    up_bps: 0,
    rx_bytes: 0,
    tx_bytes: 0,
    online: true,
  }
}

export function joinedRoom(name: string, online: boolean): AccountView['rooms'][number] {
  const member = {
    account_id: 'a1',
    nickname: 'Gabi',
    address: '10.20.3.3',
    owner: false,
    online,
    switched_off: false,
    name_taken: false,
  }
  const room = {
    id: name,
    name,
    code: 'K7Q4MX',
    owner_id: 'a2',
    max_members: 8,
    subnet: '10.20.3.0/24',
    created_at: '2026-12-15T00:00:00Z',
    members: [member],
  }
  return { room, member }
}

export function accountView(change: Partial<AccountView> = {}): AccountView {
  return {
    id: 'a1',
    email: 'gabi@exemplo.com',
    nickname: 'Gabi',
    name: 'Gabi',
    role: 'user',
    suspended: false,
    inviteId: null,
    createdAt: new Date('2026-12-14T23:31:00Z'),
    roomsOnline: false,
    devices: [],
    tunnels: [],
    rooms: [],
    connected: false,
    problem: null,
    tone: 'offline',
    ...change,
  }
}
