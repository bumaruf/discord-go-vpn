import type { AccountLabels } from '@/lib/devices'
import { deviceName } from './device-name'
import { isAccountKey, ownerKey, ownerLabel } from './owner-groups'
import type { ListedDevice } from './listed-devices'

/** Off the tunnel for longer than this, a device is listed only under the `inactive` status. */
export const INACTIVE_AFTER_DAYS = 15
const DAY_MS = 24 * 60 * 60 * 1000

/** Every status but `inactive` leaves the inactive devices out. */
export type StatusFilter = 'all' | 'online' | 'offline' | 'inactive'
export type SortKey = 'name' | 'traffic' | 'session'
export type SortDir = 'asc' | 'desc'

/** Everything the toolbar sets. It lives in the query string, so a filtered view can be linked. */
export interface DeviceFilters {
  query: string
  status: StatusFilter
  /** Owner keys to show (`ownerKey`). Empty shows every device. */
  owners: string[]
  group: boolean
  /** Missing is the default order: whoever is on the tunnel first, then by name. */
  sort?: SortKey
  dir: SortDir
}

/** `''` can't travel in a list separated by commas. */
const NO_ACCOUNT_PARAM = 'none'

/** Links from before `status=inactive` asked for the inactive devices with this key (docs/legacy.md). */
const LEGACY_INACTIVE_PARAM = 'inactive'

/** The query string keys this page owns, besides `device`. */
const FILTER_PARAMS = ['q', 'status', 'invite', 'group', LEGACY_INACTIVE_PARAM, 'sort', 'dir']

const STATUSES: StatusFilter[] = ['all', 'online', 'offline', 'inactive']
const SORT_KEYS: SortKey[] = ['name', 'traffic', 'session']

export function parseFilters(params: URLSearchParams): DeviceFilters {
  const status = params.get('status') as StatusFilter
  const sort = params.get('sort') as SortKey
  // A v1 token's id, in a link from when the filter took those, names no owner and is skipped.
  const owners = (params.get('invite') ?? '')
    .split(',')
    .filter((key) => key === NO_ACCOUNT_PARAM || isAccountKey(key))

  return {
    query: params.get('q') ?? '',
    status: STATUSES.includes(status)
      ? status
      : params.get(LEGACY_INACTIVE_PARAM) === '1'
        ? 'inactive'
        : 'all',
    owners: owners.map((key) => (key === NO_ACCOUNT_PARAM ? '' : key)),
    group: params.get('group') === '1',
    sort: SORT_KEYS.includes(sort) ? sort : undefined,
    dir: params.get('dir') === 'desc' ? 'desc' : 'asc',
  }
}

/** Writes the filters over `params`, leaving out what is at its default and keeping other keys. */
export function filtersToParams(filters: DeviceFilters, params: URLSearchParams): URLSearchParams {
  const next = new URLSearchParams(params)
  for (const key of FILTER_PARAMS) next.delete(key)

  if (filters.query) next.set('q', filters.query)
  if (filters.status !== 'all') next.set('status', filters.status)
  if (filters.owners.length > 0) {
    next.set('invite', filters.owners.map((key) => key || NO_ACCOUNT_PARAM).join(','))
  }
  if (filters.group) next.set('group', '1')
  if (filters.sort) {
    next.set('sort', filters.sort)
    if (filters.dir === 'desc') next.set('dir', 'desc')
  }
  return next
}

/** How many filters narrow the list, for the badge on the button that holds the hidden ones. */
export function hiddenFilterCount(filters: DeviceFilters): number {
  return filters.owners.length + Number(filters.group)
}

/** A device holding a lease is active however long ago it leased. */
export function isInactive(device: ListedDevice, now = Date.now()): boolean {
  if (device.peer) return false
  const seen = device.lastSeenAt ? Date.parse(device.lastSeenAt) : NaN
  return !(now - seen <= INACTIVE_AFTER_DAYS * DAY_MS)
}

export function filterDevices(
  devices: ListedDevice[],
  filters: DeviceFilters,
  labels: AccountLabels | null,
  now = Date.now(),
): ListedDevice[] {
  const terms = normalize(filters.query).split(/\s+/).filter(Boolean)
  const owners = new Set(filters.owners)

  return devices.filter((device) => {
    if ((filters.status === 'inactive') !== isInactive(device, now)) return false
    const online = device.peer?.online ?? false
    if (filters.status === 'online' && !online) return false
    if (filters.status === 'offline' && online) return false
    if (owners.size > 0 && !owners.has(ownerKey(device))) return false
    if (terms.length === 0) return true

    const haystack = normalize(
      [
        deviceName(device),
        device.peer?.ip,
        device.originIp,
        device.origin,
        ownerLabel(device, labels),
      ].join(' '),
    )
    return terms.every((term) => haystack.includes(term))
  })
}

export function sortDevices(devices: ListedDevice[], filters: DeviceFilters): ListedDevice[] {
  const { sort } = filters
  if (!sort) return [...devices].sort(byOnlineThenName)

  const sign = filters.dir === 'desc' ? -1 : 1
  return [...devices].sort((a, b) => {
    if (sort === 'name') return sign * byName(a, b)
    const left = sortValue(a, sort)
    const right = sortValue(b, sort)
    // A device off the tunnel has nothing to compare, so it stays at the bottom either way.
    if (left === undefined || right === undefined) {
      return Number(left === undefined) - Number(right === undefined) || byName(a, b)
    }
    return sign * (left - right) || byName(a, b)
  })
}

function sortValue(device: ListedDevice, sort: 'traffic' | 'session'): number | undefined {
  const peer = device.peer
  if (!peer) return undefined
  return sort === 'traffic' ? peer.down_bps + peer.up_bps : peer.rx_bytes + peer.tx_bytes
}

/** Sorting by name keeps rows still while the stream ticks, which sorting by traffic wouldn't. */
function byOnlineThenName(a: ListedDevice, b: ListedDevice): number {
  const online = Number(b.peer?.online ?? false) - Number(a.peer?.online ?? false)
  return online || byName(a, b)
}

function byName(a: ListedDevice, b: ListedDevice): number {
  return deviceName(a).localeCompare(deviceName(b), 'pt-BR', { sensitivity: 'base' })
}

/** Lowercase and without accents, so "joao" finds "João". */
function normalize(text: string): string {
  return text
    .normalize('NFD')
    .replace(/\p{Diacritic}/gu, '')
    .toLowerCase()
}
