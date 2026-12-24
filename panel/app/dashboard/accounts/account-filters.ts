import type { AccountView } from '@/lib/account-view'

export const ACCOUNT_FILTERS = ['all', 'connected', 'problem', 'inactive'] as const
export type AccountFilter = (typeof ACCOUNT_FILTERS)[number]

export const ACCOUNT_ORDERS = ['activity', 'usage', 'name'] as const
export type AccountOrder = (typeof ACCOUNT_ORDERS)[number]

export const FILTER_PARAM = 'filter'
export const ORDER_PARAM = 'order'

const INACTIVE_AFTER_MS = 15 * 86_400_000

export function parseAccountFilter(value: string | null): AccountFilter {
  return ACCOUNT_FILTERS.find((filter) => filter === value) ?? ACCOUNT_FILTERS[0]
}

export function parseAccountOrder(value: string | null): AccountOrder {
  return ACCOUNT_ORDERS.find((order) => order === value) ?? ACCOUNT_ORDERS[0]
}

/** Writes one of the list's keys over `params`, leaving its default out. */
export function withListParam(
  params: URLSearchParams,
  key: string,
  value: AccountFilter | AccountOrder,
): URLSearchParams {
  const next = new URLSearchParams(params)
  if (value === ACCOUNT_FILTERS[0] || value === ACCOUNT_ORDERS[0]) next.delete(key)
  else next.set(key, value)
  return next
}

function isInactive({ connected, lastSeenAt, createdAt }: AccountView, now: Date): boolean {
  if (connected) return false
  const since = lastSeenAt ? Date.parse(lastSeenAt) : createdAt.getTime()
  return now.getTime() - since > INACTIVE_AFTER_MS
}

export function filterAccounts(
  accounts: AccountView[],
  filter: AccountFilter,
  now = new Date(),
): AccountView[] {
  const keeps: Record<AccountFilter, (account: AccountView) => boolean> = {
    all: () => true,
    connected: (account) => account.connected,
    problem: (account) => account.problem !== null,
    inactive: (account) => isInactive(account, now),
  }
  return accounts.filter(keeps[filter])
}

export function countAccounts(
  accounts: AccountView[],
  now = new Date(),
): Record<AccountFilter, number> {
  const count = (filter: AccountFilter) => filterAccounts(accounts, filter, now).length
  return {
    all: accounts.length,
    connected: count('connected'),
    problem: count('problem'),
    inactive: count('inactive'),
  }
}

type Compare = (a: AccountView, b: AccountView) => number

const byName: Compare = (a, b) => a.name.localeCompare(b.name, 'pt-BR')

const byActivity: Compare = (a, b) => {
  if (a.connected !== b.connected) return a.connected ? -1 : 1
  // Handshakes come every few seconds: compared, they would keep swapping the connected rows.
  return a.connected ? 0 : (b.lastSeenAt ?? '').localeCompare(a.lastSeenAt ?? '')
}

/** `usage` is in bytes, by account id. */
export function sortAccounts(
  accounts: AccountView[],
  order: AccountOrder,
  usage: Record<string, number>,
): AccountView[] {
  const compare: Record<AccountOrder, Compare> = {
    activity: byActivity,
    usage: (a, b) => (usage[b.id] ?? 0) - (usage[a.id] ?? 0),
    name: byName,
  }
  return accounts.toSorted((a, b) => compare[order](a, b) || byName(a, b))
}
