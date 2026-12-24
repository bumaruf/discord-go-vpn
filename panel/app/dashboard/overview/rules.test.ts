import { describe, expect, it } from 'vitest'
import type { AuditLogEntry } from '@/lib/audit'
import {
  auditSentence,
  formatDaysOfMonth,
  formatMoment,
  overviewHeadline,
  overviewNotices,
  usageRanking,
  type ServerState,
} from './rules'

const TB = 1024 ** 4

const healthy: ServerState = {
  link: 'live',
  silentFor: null,
  lastSnapshotAt: '14:18',
  databaseAnswers: true,
  connectedAccounts: 6,
  connectedDevices: 5,
  tunnels: { used: 5, limit: 50 },
  monthTraffic: { used: 0.4 * TB, limit: 10 * TB },
}

describe('overviewHeadline', () => {
  it('says everything is up and how many accounts are connected', () => {
    expect(overviewHeadline(healthy)).toEqual({
      tone: 'online',
      text: 'Tudo no ar · 6 contas conectadas',
    })
  })

  it.each([
    [1, 'Tudo no ar · 1 conta conectada'],
    [0, 'Tudo no ar · nenhuma conta conectada'],
  ])('agrees with %i connected', (connectedAccounts, text) => {
    expect(overviewHeadline({ ...healthy, connectedAccounts }).text).toBe(text)
  })

  it('warns from 90% of the tunnels', () => {
    expect(overviewHeadline({ ...healthy, tunnels: { used: 44, limit: 50 } }).tone).toBe('online')
    expect(overviewHeadline({ ...healthy, tunnels: { used: 45, limit: 50 } })).toEqual({
      tone: 'idle',
      text: 'Túneis quase no limite · 6 contas conectadas',
    })
  })

  it('says when no tunnel is left', () => {
    expect(overviewHeadline({ ...healthy, tunnels: { used: 50, limit: 50 } }).text).toBe(
      'Túneis no limite · 6 contas conectadas',
    )
  })

  it('warns from 90% of the monthly quota', () => {
    const state = { ...healthy, monthTraffic: { used: 9 * TB, limit: 10 * TB } }
    expect(overviewHeadline(state).text).toBe('Cota do mês quase no fim · 6 contas conectadas')
  })

  it('counts devices when the database cannot name the accounts', () => {
    expect(
      overviewHeadline({ ...healthy, databaseAnswers: false, connectedAccounts: null }),
    ).toEqual({ tone: 'blocked', text: 'O banco não respondeu · 5 dispositivos conectados' })
  })

  it('puts a silent server before everything else', () => {
    const state: ServerState = {
      ...healthy,
      link: 'down',
      silentFor: 'há 2 min',
      databaseAnswers: false,
    }
    expect(overviewHeadline(state)).toEqual({
      tone: 'blocked',
      text: 'O servidor não responde há 2 min',
    })
    expect(overviewHeadline({ ...state, silentFor: null }).text).toBe('O servidor não responde')
  })

  it('claims nothing before the first snapshot', () => {
    expect(overviewHeadline({ ...healthy, link: 'waiting', databaseAnswers: false })).toEqual({
      tone: 'offline',
      text: 'Conectando ao servidor',
    })
  })
})

describe('overviewNotices', () => {
  it('has nothing to say when there is nothing to do', () => {
    expect(overviewNotices(healthy)).toEqual([])
    expect(overviewNotices({ ...healthy, link: 'waiting', databaseAnswers: false })).toEqual([])
  })

  it('says what happens when the tunnels run out', () => {
    expect(overviewNotices({ ...healthy, tunnels: { used: 47, limit: 50 } })).toEqual([
      {
        kind: 'tunnels',
        tone: 'warning',
        title: '47 de 50 túneis do Discord em uso',
        text: 'Quando chegar a 50, quem tentar conectar fica de fora. Esse limite é fixo na instalação.',
      },
    ])
  })

  it('speaks in the present once they ran out', () => {
    const [notice] = overviewNotices({ ...healthy, tunnels: { used: 50, limit: 50 } })
    expect(notice.text).toBe(
      'Quem tentar conectar agora fica de fora. Esse limite é fixo na instalação.',
    )
  })

  it('warns about the quota next to the tunnels', () => {
    const notices = overviewNotices({
      ...healthy,
      tunnels: { used: 47, limit: 50 },
      monthTraffic: { used: 9.2 * TB, limit: 10 * TB },
    })
    expect(notices.map((n) => n.title)).toEqual([
      '47 de 50 túneis do Discord em uso',
      '9,2 TB de 10 TB da cota do mês',
    ])
  })

  it('ignores a limit the server did not report and a quota nobody set', () => {
    expect(
      overviewNotices({ ...healthy, tunnels: { used: 3, limit: 0 }, monthTraffic: null }),
    ).toEqual([])
  })

  it('tells the time of the last snapshot when the server is silent, and only that', () => {
    const notices = overviewNotices({
      ...healthy,
      link: 'down',
      databaseAnswers: false,
      tunnels: { used: 50, limit: 50 },
    })
    expect(notices).toHaveLength(1)
    expect(notices[0]).toMatchObject({ kind: 'server', tone: 'error' })
    expect(notices[0].text).toContain('Abaixo está o último retrato, das 14:18.')
  })

  it('does not promise a snapshot that never came', () => {
    const [notice] = overviewNotices({ ...healthy, link: 'down', lastSnapshotAt: null })
    expect(notice.text).not.toContain('retrato')
  })

  it('says the database is down, still warning about the tunnels', () => {
    const notices = overviewNotices({
      ...healthy,
      databaseAnswers: false,
      monthTraffic: null,
      tunnels: { used: 47, limit: 50 },
    })
    expect(notices.map((n) => n.kind)).toEqual(['database', 'tunnels'])
  })
})

describe('usageRanking', () => {
  const names = new Map(['a', 'b', 'c', 'd', 'e', 'f', 'g'].map((id) => [id, id.toUpperCase()]))
  const used = (accountId: string, total: number) => ({
    accountId,
    download: total * 0.75,
    upload: total * 0.25,
  })

  it('lists five accounts and sums the others', () => {
    const accounts = [
      used('a', 100),
      used('b', 80),
      used('c', 60),
      used('d', 40),
      used('e', 20),
      used('f', 12),
      used('g', 8),
    ]
    const rows = usageRanking(accounts, names, 320)
    expect(rows.map((r) => [r.label, r.bytes, r.accountId])).toEqual([
      ['A', 100, 'a'],
      ['B', 80, 'b'],
      ['C', 60, 'c'],
      ['D', 40, 'd'],
      ['E', 20, 'e'],
      ['Outras 2 contas', 20, null],
    ])
    expect(rows.map((r) => r.percent)).toEqual([100, 80, 60, 40, 20, 20])
  })

  it('writes a single other account in the singular', () => {
    const accounts = ['a', 'b', 'c', 'd', 'e', 'f'].map((id) => used(id, 4))
    expect(usageRanking(accounts, names, 24).at(-1)?.label).toBe('Outra conta')
  })

  it('shows what belongs to no account, up to the period total', () => {
    const rows = usageRanking([used('a', 100)], names, 300)
    expect(rows).toEqual([
      { accountId: 'a', label: 'A', bytes: 100, percent: 50 },
      { accountId: null, label: 'Fora das contas', bytes: 200, percent: 100 },
    ])
  })

  it('ignores the traffic of the seconds between the two readings', () => {
    expect(usageRanking([used('a', 1000)], names, 1004)).toHaveLength(1)
    expect(usageRanking([used('a', 1000)], names, 990)).toHaveLength(1)
  })

  it('still counts an account that is gone', () => {
    expect(usageRanking([used('z', 10)], names, 10)[0]).toMatchObject({
      accountId: null,
      label: 'Conta removida',
    })
  })
})

describe('auditSentence', () => {
  const entry: AuditLogEntry = {
    id: '1',
    at: new Date(),
    actorId: 'rafa',
    action: 'suspendAccount',
    target: 'iuri',
    ok: true,
    detail: '',
  }
  const text = { action: 'Suspendeu a conta', target: 'Iuri', result: null }
  const accounts = { rafa: 'Rafa', lia: 'Lia' }

  it('calls the admin who is looking "Você"', () => {
    expect(auditSentence(entry, text, accounts, 'rafa')).toBe('Você suspendeu a conta Iuri')
  })

  it('names another admin', () => {
    expect(auditSentence(entry, text, accounts, 'lia')).toBe('Rafa suspendeu a conta Iuri')
    expect(auditSentence({ ...entry, actorId: 'x' }, text, accounts, 'lia')).toBe(
      'Alguém suspendeu a conta Iuri',
    )
  })

  it('does not say twice what is gone', () => {
    const gone = { action: 'Revogou a chave', target: 'chave excluída', result: null }
    expect(auditSentence(entry, gone, accounts, 'rafa')).toBe('Você revogou a chave excluída')
  })

  it('leaves out a target the action does not have', () => {
    const saved = { action: 'Mudou as configurações', target: '', result: null }
    expect(auditSentence(entry, saved, accounts, 'rafa')).toBe('Você mudou as configurações')
  })
})

describe('formatMoment', () => {
  const now = new Date('2026-12-24T14:20:00-03:00')
  it.each([
    ['2026-12-24T13:52:00-03:00', 'hoje, 13:52'],
    ['2026-12-24T00:10:00-03:00', 'hoje, 00:10'],
    // Already the 24th in UTC, where the Worker runs.
    ['2026-12-23T22:40:00-03:00', 'ontem, 22:40'],
    ['2026-12-14T20:14:00-03:00', '14/12, 20:14'],
    ['2025-12-24T20:14:00-03:00', '24/12/2025, 20:14'],
  ])('writes %s', (at, text) => {
    expect(formatMoment(new Date(at), now)).toBe(text)
  })
})

describe('formatDaysOfMonth', () => {
  it('writes the days the month traffic covers', () => {
    expect(formatDaysOfMonth('2026-12-24')).toBe('De 1º a 24 de dezembro')
    expect(formatDaysOfMonth('2026-03-01')).toBe('Só 1º de março')
  })
})
