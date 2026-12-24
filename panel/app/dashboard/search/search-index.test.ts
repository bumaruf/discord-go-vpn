import { describe, expect, it } from 'vitest'
import type { LivePeer } from '@/lib/live-snapshot'
import { opensSearch, search, type SearchIndex } from './search-index'

const NOW = new Date('2026-12-24T18:00:00Z').getTime()

const index: SearchIndex = {
  accounts: [
    { id: 'a1', nickname: 'Gabi', email: 'gabi@exemplo.com', suspended: false, roomsOnline: false },
    { id: 'a2', nickname: 'Téo', email: 'teo@exemplo.com', suspended: false, roomsOnline: true },
    { id: 'a3', nickname: '', email: 'iuri@exemplo.com', suspended: true, roomsOnline: false },
  ],
  devices: [
    {
      id: 'd1',
      accountId: 'a1',
      name: 'gabi-pc',
      osUser: 'gabi',
      lastIp: '203.0.113.7',
      lastSeenAt: '2026-12-24T14:08:00Z',
      blockedAt: '2026-12-24T14:08:00Z',
    },
    {
      id: 'd2',
      accountId: 'a2',
      name: 'Estação',
      lastIp: '198.51.100.4',
      lastSeenAt: '2026-12-24T14:00:00Z',
    },
  ],
  keys: [
    {
      id: 'k1',
      label: 'Galera do Valheim',
      code: 'SHADE-7KQM-4TXA-P2WD',
      signups: 7,
      maxSignups: 8,
      state: 'active',
    },
  ],
}

const peer = (over: Partial<LivePeer>): LivePeer => ({
  id: 'lease',
  account_id: 'a2',
  device_id: 'd2',
  label: 'Estação',
  key: 'k',
  ip: '10.8.0.9',
  origin: '192.0.x.x',
  origin_ip: '192.0.2.44',
  down_bps: 0,
  up_bps: 0,
  rx_bytes: 0,
  tx_bytes: 0,
  online: true,
  ...over,
})

const find = (query: string, peers: LivePeer[] = []) => search(index, peers, query, NOW)
const ids = (query: string, peers?: LivePeer[]) =>
  find(query, peers).flatMap(({ results }) => results.map(({ id }) => id))

describe('search', () => {
  it('groups what it finds, each opening its page', () => {
    expect(find('ga')).toEqual([
      {
        title: 'Contas',
        more: 0,
        results: [
          {
            id: 'account-a1',
            kind: 'account',
            href: '/dashboard/accounts/a1',
            title: 'Gabi',
            detail: 'gabi@exemplo.com · não consegue conectar',
            tone: 'blocked',
          },
        ],
      },
      {
        title: 'Dispositivos',
        more: 0,
        results: [
          {
            id: 'device-d1',
            kind: 'device',
            href: '/dashboard/accounts/a1?device=d1',
            title: 'gabi-pc · gabi',
            detail: 'De Gabi · bloqueado hoje, 11:08',
          },
        ],
      },
      {
        title: 'Chaves de acesso',
        more: 0,
        results: [
          {
            id: 'key-k1',
            kind: 'key',
            href: '/dashboard/invites?key=k1',
            title: 'Galera do Valheim',
            detail: '7 de 8 pessoas · ativa',
          },
        ],
      },
    ])
  })

  it.each([
    ['', []],
    ['   ', []],
    ['nada', []],
    ['TEO', ['account-a2']],
    ['téo exemplo', ['account-a2']],
    ['téo gabi', []],
    ['estacao', ['device-d2']],
    ['valheim galera', ['key-k1']],
    ['7kqm-4txa', ['key-k1']],
    ['203.0.113.7', ['device-d1']],
  ])('finds %j', (query, found) => {
    expect(ids(query)).toEqual(found)
  })

  it('finds a device by its live addresses, and shows them masked', () => {
    expect(ids('192.0.2.44')).toEqual([])
    const detail = (query: string) => find(query, [peer({})])[0].results[0].detail
    expect(detail('192.0.2.44')).toBe('De Téo · conectado agora · 192.0.x.x')
    expect(detail('10.8.0.9')).toBe('De Téo · conectado agora · 10.8.x.x')
    expect(detail('estacao')).toBe('De Téo · conectado agora')
  })

  it('finds a machine on the tunnel that the database did not register', () => {
    const [group] = find('novo', [peer({ id: 'l9', device_id: undefined, label: 'pc-novo' })])
    expect(group.results).toMatchObject([
      { id: 'device-l9', href: '/dashboard/accounts/a2', title: 'pc-novo' },
    ])
  })

  it('says how the account is', () => {
    const account = (query: string, peers?: LivePeer[]) => find(query, peers)[0].results[0]
    expect(account('iuri')).toMatchObject({
      title: 'iuri@exemplo.com',
      detail: 'Ainda sem apelido · suspensa',
      tone: 'blocked',
    })
    expect(account('teo')).toMatchObject({ detail: 'teo@exemplo.com · conectada', tone: 'online' })
  })

  it('puts what starts with the query first, and counts what it leaves out', () => {
    const accounts = Array.from({ length: 10 }, (_, i) => ({
      ...index.accounts[0],
      id: `n${i}`,
      nickname: i === 9 ? 'Ana' : `Mariana ${i}`,
    }))
    const [group] = search({ accounts, devices: [], keys: [] }, [], 'ana', NOW)
    expect(group.results[0].title).toBe('Ana')
    expect(group.results).toHaveLength(6)
    expect(group.more).toBe(4)
  })
})

describe('opensSearch', () => {
  const press = (key: string, over = {}) => ({
    key,
    ctrlKey: false,
    metaKey: false,
    altKey: false,
    target: null,
    ...over,
  })

  it.each([
    ['/', {}, true],
    ['k', { ctrlKey: true }, true],
    ['K', { metaKey: true }, true],
    ['k', {}, false],
    ['/', { ctrlKey: true }, false],
    ['k', { ctrlKey: true, altKey: true }, false],
    ['/', { target: { tagName: 'INPUT' } }, false],
    ['k', { ctrlKey: true, target: { tagName: 'TEXTAREA' } }, false],
    ['/', { target: { tagName: 'DIV', isContentEditable: true } }, false],
    ['/', { target: { tagName: 'BUTTON' } }, true],
  ])('on %j with %o is %s', (key, over, opens) => {
    expect(opensSearch(press(key, over))).toBe(opens)
  })
})
