import { parseFilters } from './device-filters'
import type { ListedDevice } from './listed-devices'
import { isAccountKey } from './owner-groups'

/** The two device lists: `accounts` is "Quem está usando", `tokens` is the v1 area. */
export type DeviceScope = 'accounts' | 'tokens'

type Owned = Pick<ListedDevice, 'inviteId' | 'accountId'>

/**
 * A v1 device an account adopted keeps its invite, so the account wins. A device with neither goes
 * with the accounts: every machine is on one of the lists.
 */
export function scopeOf(device: Owned): DeviceScope {
  return !device.accountId && device.inviteId ? 'tokens' : 'accounts'
}

export function devicesInScope(devices: ListedDevice[], scope: DeviceScope): ListedDevice[] {
  return devices.filter((device) => scopeOf(device) === scope)
}

/**
 * The list a link's device or owner filter is on, for links from when one page listed both
 * (docs/legacy.md) or to a device an account has adopted since. `null` when the link names neither.
 */
export function linkedScope(params: URLSearchParams, devices: ListedDevice[]): DeviceScope | null {
  const device = devices.find(({ id }) => id === params.get('device'))
  if (device) return scopeOf(device)

  const owners = new Set(
    parseFilters(params).invites.map((key) => (key && !isAccountKey(key) ? 'tokens' : 'accounts')),
  )
  return owners.size === 1 ? [...owners][0] : null
}
