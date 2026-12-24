import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { GET } from './route'

const auth = vi.hoisted(() => vi.fn())
const readProvisiond = vi.hoisted(() => vi.fn())
vi.mock('@/auth', () => ({ auth }))
vi.mock('@/lib/provisiond', () => ({ readProvisiond }))

const ANSWERS: Record<string, unknown> = {
  '/admin/accounts': {
    accounts: [
      {
        id: 'a1',
        email: 'gabi@exemplo.com',
        nickname: 'Gabi',
        role: 'admin',
        status: 'suspended',
        invite_id: 'k1',
        created_at: '2026-12-14T12:00:00Z',
        rooms_online: true,
      },
    ],
  },
  '/admin/devices': {
    devices: [
      {
        id: 'd1',
        account_id: 'a1',
        name: 'gabi-pc',
        os_user: 'gabi',
        app_version: 'v2.0.0',
        last_ip: '203.0.113.7',
        first_seen_at: '2026-12-14T12:00:00Z',
        last_seen_at: '2026-12-24T12:00:00Z',
        access_count: 3,
        blocked_at: '2026-12-24T14:08:00Z',
      },
    ],
    account_labels: {},
  },
  '/admin/invites': {
    invites: [
      {
        id: 'k1',
        label: 'Primos',
        kind: 'global',
        status: 'revoked',
        created_at: '2026-12-01T12:00:00Z',
        code: 'SHADE-J3VN-Q8CE-6RHY',
        max_signups: 10,
        signup_count: 4,
        expires_at: null,
      },
    ],
  },
}

beforeEach(() => {
  auth.mockResolvedValue({ user: { id: 'admin', role: 'admin' } })
  readProvisiond.mockImplementation(async (path: string) => ANSWERS[path])
  vi.spyOn(console, 'error').mockImplementation(() => {})
})

afterEach(() => {
  vi.resetAllMocks()
})

describe('GET /dashboard/search/data', () => {
  it.each([
    [401, null],
    [403, { user: { id: 'someone', role: 'user' } }],
  ])('answers %i without an admin, reading nothing', async (status, session) => {
    auth.mockResolvedValue(session)
    expect((await GET()).status).toBe(status)
    expect(readProvisiond).not.toHaveBeenCalled()
  })

  it('sends only what the search reads or shows', async () => {
    const response = await GET()

    expect(response.headers.get('Cache-Control')).toBe('no-store')
    expect(await response.json()).toEqual({
      accounts: [
        {
          id: 'a1',
          nickname: 'Gabi',
          email: 'gabi@exemplo.com',
          suspended: true,
          roomsOnline: true,
        },
      ],
      devices: [
        {
          id: 'd1',
          accountId: 'a1',
          name: 'gabi-pc',
          osUser: 'gabi',
          lastIp: '203.0.113.7',
          lastSeenAt: '2026-12-24T12:00:00Z',
          blockedAt: '2026-12-24T14:08:00Z',
        },
      ],
      keys: [
        {
          id: 'k1',
          label: 'Primos',
          code: 'SHADE-J3VN-Q8CE-6RHY',
          signups: 4,
          maxSignups: 10,
          state: 'revoked',
        },
      ],
    })
  })

  it('answers 503 when the database does not answer', async () => {
    readProvisiond.mockRejectedValue(new Error('down'))
    expect((await GET()).status).toBe(503)
  })
})
