import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { Account } from './accounts'

vi.mock('./accounts', () => ({ listAccounts: vi.fn() }))

import { listAccounts } from './accounts'
import { PASSWORD_ADMIN_ID } from './admin'
import { ADMIN_RECHECK_MS, recheckAdmin } from './admin-recheck'

const NOW = Date.parse('2026-12-14T12:00:00Z')

function account(over: Partial<Account>): Account {
  return {
    id: 'acc1',
    email: 'otavio@exemplo.com',
    nickname: 'otavio',
    role: 'admin',
    suspended: false,
    inviteId: null,
    createdAt: new Date(0),
    roomsOnline: false,
    ...over,
  }
}

beforeEach(() => {
  vi.mocked(listAccounts).mockReset()
})

describe('recheckAdmin', () => {
  it('keeps a token checked recently without asking the server', async () => {
    const token = { uid: 'acc1', role: 'admin' as const, checkedAt: NOW - ADMIN_RECHECK_MS + 1000 }
    expect(await recheckAdmin(token, NOW)).toBe(token)
    expect(listAccounts).not.toHaveBeenCalled()
  })

  it('renews the check of an account still an active admin', async () => {
    vi.mocked(listAccounts).mockResolvedValue([account({})])
    expect(await recheckAdmin({ uid: 'acc1', role: 'admin' }, NOW)).toMatchObject({
      checkedAt: NOW,
    })
  })

  it.each([
    ['suspended', account({ suspended: true })],
    ['no longer an admin', account({ role: 'user' })],
  ])('ends the session of an account %s', async (_, found) => {
    vi.mocked(listAccounts).mockResolvedValue([found])
    expect(await recheckAdmin({ uid: 'acc1', role: 'admin' }, NOW)).toBeNull()
  })

  it('ends the session of an account that is gone', async () => {
    vi.mocked(listAccounts).mockResolvedValue([])
    expect(await recheckAdmin({ uid: 'acc1', role: 'admin' }, NOW)).toBeNull()
  })

  it('keeps the session while the server does not answer', async () => {
    vi.mocked(listAccounts).mockImplementation(async () => {
      throw new Error('provisiond down')
    })
    const token = { uid: 'acc1', role: 'admin' as const }
    expect(await recheckAdmin(token, NOW)).toBe(token)
  })

  it('leaves the password login, which has no account, alone', async () => {
    const token = { uid: PASSWORD_ADMIN_ID, role: 'admin' as const }
    expect(await recheckAdmin(token, NOW)).toBe(token)
    expect(listAccounts).not.toHaveBeenCalled()
  })
})
