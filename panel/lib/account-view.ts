import type { StatusTone } from '@/components/ui/status-dot'
import { accountName } from './account-name'
import type { Account } from './accounts'
import type { Device } from './devices'
import { listedDevices, type ListedDevice } from './listed-devices'
import type { LivePeer } from './live-snapshot'
import type { Room } from './rooms'

/** What the database knows about the people of the server. */
export interface AccountDirectory {
  accounts: Account[]
  devices: Device[]
  /** `null` when the server runs without rooms, or didn't answer about them. */
  rooms: Room[] | null
}

/** Why an account, or part of it, can't connect. */
export type AccountProblem = 'suspended' | 'all-blocked' | 'some-blocked'

export interface AccountRoom {
  room: Room
  member: Room['members'][number]
}

/** An account with everything the panel knows about it, live and stored. */
export interface AccountView extends Account {
  name: string
  /** On the tunnel first, then the last seen. */
  devices: ListedDevice[]
  /** The devices on the Discord tunnel now. */
  tunnels: ListedDevice[]
  rooms: AccountRoom[]
  connected: boolean
  problem: AccountProblem | null
  tone: StatusTone
  /** ISO; missing for an account that never used the tunnel, the only thing that registers a device. */
  lastSeenAt?: string
}

export function accountViews(
  { accounts, devices, rooms }: AccountDirectory,
  peers: LivePeer[],
): AccountView[] {
  const devicesByAccount = Map.groupBy(listedDevices(devices, peers), (d) => d.accountId)

  return accounts.map((account) => {
    const own = [...(devicesByAccount.get(account.id) ?? [])].sort(byOnlineThenSeen)
    const tunnels = own.filter((device) => device.peer?.online)

    return {
      ...account,
      name: accountName(account),
      devices: own,
      tunnels,
      rooms: (rooms ?? []).flatMap((room) => {
        const member = room.members.find((m) => m.account_id === account.id)
        return member ? [{ room, member }] : []
      }),
      ...accountState(account, own, tunnels.length > 0),
      lastSeenAt: own
        .map((device) => device.lastSeenAt)
        .filter((seen) => seen !== undefined)
        .sort()
        .at(-1),
    }
  })
}

/** What the account is using now, in the words of the accounts list. */
export function accountSummary(account: AccountView): string {
  if (account.problem === 'suspended') return 'Suspensa'
  if (account.problem === 'all-blocked' && !account.connected) return 'Não consegue conectar'
  if (!account.connected) return 'Desconectada'

  const roomsOn = account.rooms.filter(({ member }) => member.online).length
  const rooms = roomsOn === 0 ? '' : roomsOn === 1 ? '1 sala' : `${roomsOn} salas`
  if (account.tunnels.length === 0) return rooms || 'Salas desligadas'
  return rooms ? `Discord e ${rooms}` : 'Discord'
}

/** `onTunnel`: one of the devices is on the Discord tunnel now. */
export function accountState(
  account: Pick<Account, 'suspended' | 'roomsOnline'>,
  devices: Pick<ListedDevice, 'blockedAt'>[],
  onTunnel: boolean,
): Pick<AccountView, 'connected' | 'problem' | 'tone'> {
  const connected = onTunnel || account.roomsOnline
  const problem = findProblem(account, devices)
  return { connected, problem, tone: accountTone(connected, problem) }
}

function findProblem(
  account: Pick<Account, 'suspended'>,
  devices: Pick<ListedDevice, 'blockedAt'>[],
): AccountProblem | null {
  if (account.suspended) return 'suspended'
  const blocked = devices.filter((device) => device.blockedAt).length
  if (blocked === 0) return null
  return blocked === devices.length ? 'all-blocked' : 'some-blocked'
}

function accountTone(connected: boolean, problem: AccountProblem | null): StatusTone {
  if (problem === 'suspended') return 'blocked'
  if (connected) return 'online'
  return problem === 'all-blocked' ? 'blocked' : 'offline'
}

function byOnlineThenSeen(a: ListedDevice, b: ListedDevice): number {
  return (
    Number(b.peer?.online ?? false) - Number(a.peer?.online ?? false) ||
    (b.lastSeenAt ?? '').localeCompare(a.lastSeenAt ?? '')
  )
}
