import { describe, expect, it } from 'vitest'
import type { AccountView } from '@/lib/account-view'
import {
  countAccounts,
  FILTER_PARAM,
  filterAccounts,
  parseAccountFilter,
  parseAccountOrder,
  sortAccounts,
  withListParam,
} from './account-filters'

const now = new Date('2026-12-24T15:00:00Z')

const view = (id: string, change: Partial<AccountView> = {}): AccountView => ({
  id,
  email: `${id}@exemplo.com`,
  nickname: id,
  name: id,
  role: 'user',
  suspended: false,
  inviteId: null,
  createdAt: new Date('2026-12-01T00:00:00Z'),
  roomsOnline: false,
  devices: [],
  tunnels: [],
  rooms: [],
  connected: false,
  problem: null,
  tone: 'offline',
  lastSeenAt: '2026-12-22T00:00:00Z',
  ...change,
})

const online = view('Lia', { connected: true, lastSeenAt: '2026-12-24T14:59:50Z' })
const inRooms = view('Bia', { connected: true, lastSeenAt: undefined })
const blocked = view('Gabi', { problem: 'some-blocked', lastSeenAt: '2026-12-24T11:00:00Z' })
const recent = view('Érico', { lastSeenAt: '2026-12-09T15:00:00Z' })
const inactive = view('Tom', { lastSeenAt: '2026-12-09T14:59:59Z' })
const never = view('Marcos', { lastSeenAt: undefined })
const accounts = [never, inactive, online, recent, blocked, inRooms]

const names = (list: AccountView[]) => list.map((account) => account.name)

describe('filterAccounts', () => {
  it.each([
    ['all', ['Marcos', 'Tom', 'Lia', 'Érico', 'Gabi', 'Bia']],
    ['connected', ['Lia', 'Bia']],
    ['problem', ['Gabi']],
    ['inactive', ['Marcos', 'Tom']],
  ] as const)('keeps the accounts that are %s', (filter, kept) => {
    expect(names(filterAccounts(accounts, filter, now))).toEqual(kept)
  })

  it('gives a new account 15 days before calling it inactive', () => {
    const created = view('Novo', { lastSeenAt: undefined, createdAt: new Date('2026-12-20') })
    expect(filterAccounts([created], 'inactive', now)).toEqual([])
  })

  it('counts what each filter keeps', () => {
    expect(countAccounts(accounts, now)).toEqual({ all: 6, connected: 2, problem: 1, inactive: 2 })
  })
})

describe('sortAccounts', () => {
  it('puts who is connected first, by name, then the last seen, then who never was', () => {
    expect(names(sortAccounts(accounts, 'activity', {}))).toEqual([
      'Bia',
      'Lia',
      'Gabi',
      'Érico',
      'Tom',
      'Marcos',
    ])
  })

  it('orders by usage, and by name what used the same', () => {
    expect(names(sortAccounts(accounts, 'usage', { Tom: 5, Gabi: 9 }))).toEqual([
      'Gabi',
      'Tom',
      'Bia',
      'Érico',
      'Lia',
      'Marcos',
    ])
  })

  it('orders by name as a person would, accents aside', () => {
    expect(names(sortAccounts(accounts, 'name', {}))).toEqual([
      'Bia',
      'Érico',
      'Gabi',
      'Lia',
      'Marcos',
      'Tom',
    ])
  })
})

describe('the query string', () => {
  it('falls back to the defaults', () => {
    expect(parseAccountFilter('problem')).toBe('problem')
    expect(parseAccountFilter('nonsense')).toBe('all')
    expect(parseAccountOrder(null)).toBe('activity')
  })

  it('leaves the default out and keeps the other keys', () => {
    const query = new URLSearchParams('order=name')
    const filtered = withListParam(query, FILTER_PARAM, 'problem')
    expect(filtered.toString()).toBe('order=name&filter=problem')
    expect(withListParam(filtered, FILTER_PARAM, 'all').toString()).toBe('order=name')
  })
})
