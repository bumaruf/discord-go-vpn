import type { StatusTone } from '@/components/ui/status-dot'
import { accountName } from '@/lib/account-name'
import { deviceName } from '@/lib/device-name'
import { formatSince, maskIp } from '@/lib/format'
import type { LivePeer } from '@/lib/live-snapshot'
import { momentText } from '../audit/audit-log'
import { ACCESS_KEY_STATE_LABEL, type AccessKeyState } from '../invites/access-key-view'
import { accountHref, keyHref } from '../routes'

/** What the search reads or shows, and nothing else of the database. */
export interface SearchIndex {
  accounts: {
    id: string
    nickname: string
    email: string
    suspended: boolean
    roomsOnline: boolean
  }[]
  devices: {
    id: string
    accountId: string
    name: string
    osUser?: string
    lastIp?: string
    lastSeenAt: string
    blockedAt?: string
  }[]
  keys: {
    id: string
    label: string
    code: string
    signups: number
    maxSignups: number | null
    state: AccessKeyState
  }[]
}

type Account = SearchIndex['accounts'][number]
type Device = SearchIndex['devices'][number]
type Key = SearchIndex['keys'][number]

export interface SearchResult {
  /** Unique across the groups. */
  id: string
  kind: 'account' | 'device' | 'key'
  href: string
  title: string
  detail: string
  /** Only an account's. */
  tone?: StatusTone
}

export interface SearchGroup {
  title: string
  results: SearchResult[]
  /** How many others match. */
  more: number
}

const GROUP_LIMIT = 6

/** Every word of the query has to be somewhere in the account, device or key. */
export function search(
  index: SearchIndex,
  peers: LivePeer[],
  query: string,
  now: number,
): SearchGroup[] {
  const terms = plain(query).split(/\s+/).filter(Boolean)
  if (terms.length === 0) return []

  const owners = new Map(index.accounts.map((account) => [account.id, accountName(account)]))
  const accounts = index.accounts
    .filter(({ nickname, email }) => matches(terms, [nickname, email]))
    .map((account) => accountResult(account, index.devices, peers))
  const devices = [
    ...index.devices.map((device) => ({
      device,
      href: accountHref(device.accountId, device.id),
      live: peers.filter((peer) => peer.device_id === device.id),
    })),
    ...unregistered(index.devices, peers),
  ]
    .filter(({ device, live }) =>
      matches(terms, [device.name, device.osUser, ...addresses(device, live)]),
    )
    .map(({ device, href, live }) => ({
      id: `device-${device.id}`,
      kind: 'device' as const,
      href,
      title: deviceName(device),
      detail: deviceDetail(device, live, owners.get(device.accountId), terms, now),
    }))
  const keys = index.keys.filter(({ label, code }) => matches(terms, [label, code])).map(keyResult)

  return [
    group('Contas', accounts, terms[0]),
    group('Dispositivos', devices, terms[0]),
    group('Chaves de acesso', keys, terms[0]),
  ].filter(({ results }) => results.length > 0)
}

function plain(text: string): string {
  return text
    .normalize('NFD')
    .replace(/\p{Diacritic}/gu, '')
    .toLowerCase()
}

function matches(terms: string[], fields: (string | undefined)[]): boolean {
  const text = plain(fields.filter(Boolean).join('\n'))
  return terms.every((term) => text.includes(term))
}

function group(title: string, found: SearchResult[], term: string): SearchGroup {
  const starts = (result: SearchResult) => Number(plain(result.title).startsWith(term))
  return {
    title,
    results: found.toSorted((a, b) => starts(b) - starts(a)).slice(0, GROUP_LIMIT),
    more: Math.max(0, found.length - GROUP_LIMIT),
  }
}

function accountResult(account: Account, devices: Device[], peers: LivePeer[]): SearchResult {
  const own = devices.filter((device) => device.accountId === account.id)
  const blocked = own.filter((device) => device.blockedAt).length
  const connected =
    account.roomsOnline || peers.some((peer) => peer.account_id === account.id && peer.online)

  let state = connected ? 'conectada' : ''
  if (blocked > 0) state = blocked === 1 ? 'dispositivo bloqueado' : `${blocked} bloqueados`
  if (account.suspended) state = 'suspensa'

  let tone: StatusTone = connected ? 'online' : 'offline'
  if (account.suspended || (!connected && blocked > 0 && blocked === own.length)) tone = 'blocked'

  return {
    id: `account-${account.id}`,
    kind: 'account',
    href: accountHref(account.id),
    title: accountName(account),
    detail: joined(account.nickname ? account.email : 'Sem apelido', state),
    tone,
  }
}

function addresses(device: Device, live: LivePeer[]): string[] {
  return [...live.flatMap((peer) => [peer.origin_ip, peer.ip]), device.lastIp].filter(
    (ip) => ip !== undefined,
  )
}

function deviceDetail(
  device: Device,
  live: LivePeer[],
  owner: string | undefined,
  terms: string[],
  now: number,
): string {
  const state = device.blockedAt
    ? `bloqueado ${momentText(new Date(device.blockedAt), new Date(now))}`
    : live.some((peer) => peer.online)
      ? 'conectado agora'
      : `visto ${formatSince(device.lastSeenAt)}`

  // Said only when it is why the device was found.
  const byAddress = terms.filter((term) => !matches([term], [device.name, device.osUser]))
  const ip = addresses(device, live).find((address) =>
    byAddress.some((term) => address.toLowerCase().includes(term)),
  )
  return joined(owner && `De ${owner}`, state, ip && maskIp(ip))
}

/** On the tunnel, but not in the index: registered after it was read, or never. */
function unregistered(
  devices: Device[],
  peers: LivePeer[],
): { device: Device; href: string; live: LivePeer[] }[] {
  const known = new Set(devices.map((device) => device.id))
  return peers
    .filter((peer) => !peer.device_id || !known.has(peer.device_id))
    .map((peer) => ({
      device: {
        id: peer.id,
        accountId: peer.account_id,
        name: peer.label,
        osUser: peer.os_user,
        lastSeenAt: peer.last_handshake ?? '',
      },
      href: accountHref(peer.account_id, peer.device_id),
      live: [peer],
    }))
}

function keyResult(key: Key): SearchResult {
  const people =
    key.maxSignups === null
      ? `${key.signups} ${key.signups === 1 ? 'pessoa' : 'pessoas'}`
      : `${key.signups} de ${key.maxSignups} ${key.maxSignups === 1 ? 'pessoa' : 'pessoas'}`
  return {
    id: `key-${key.id}`,
    kind: 'key',
    href: keyHref(key.id),
    title: key.label,
    detail: joined(people, ACCESS_KEY_STATE_LABEL[key.state].toLowerCase()),
  }
}

function joined(...parts: (string | undefined)[]): string {
  return parts.filter(Boolean).join(' · ')
}

const FIELD_TAGS = ['INPUT', 'TEXTAREA', 'SELECT']

type Shortcut = Pick<KeyboardEvent, 'key' | 'ctrlKey' | 'metaKey' | 'altKey'> & { target: unknown }

/** "/", or Ctrl or Cmd with K, unless a field is taking the keys. */
export function opensSearch({ key, ctrlKey, metaKey, altKey, target }: Shortcut): boolean {
  const field = target as Partial<HTMLElement> | null
  if (altKey || field?.isContentEditable || FIELD_TAGS.includes(field?.tagName ?? '')) return false
  return ctrlKey || metaKey ? key.toLowerCase() === 'k' : key === '/'
}
