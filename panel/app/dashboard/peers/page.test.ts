import { beforeEach, expect, it, vi } from 'vitest'
import PeersPage from './page'

const requireAdminPage = vi.hoisted(() => vi.fn())
const readDevices = vi.hoisted(() => vi.fn())
vi.mock('@/lib/require-admin', () => ({ requireAdminPage }))
vi.mock('@/lib/devices', () => ({ readDevices }))
vi.mock('next/navigation', () => ({
  redirect: (href: string) => {
    throw new Error(`redirected to ${href}`)
  },
}))

const open = (query: Record<string, string | string[]>) =>
  PeersPage({ searchParams: Promise.resolve(query) })

beforeEach(() => {
  readDevices.mockResolvedValue([{ id: 'd1', accountId: 'a1' }])
})

it('goes to the accounts', async () => {
  await expect(open({})).rejects.toThrow(/redirected to \/dashboard\/accounts$/)
})

it('opens a known device in its account', async () => {
  await expect(open({ device: 'd1' })).rejects.toThrow(
    /redirected to \/dashboard\/accounts\/a1\?device=d1$/,
  )
})

it('goes to the accounts when the device is unknown or the database is down', async () => {
  await expect(open({ device: 'gone' })).rejects.toThrow(/accounts$/)
  readDevices.mockResolvedValue(null)
  await expect(open({ device: 'd1' })).rejects.toThrow(/accounts$/)
})

it('is for admins only', async () => {
  requireAdminPage.mockRejectedValueOnce(new Error('to login'))
  await expect(open({ device: 'd1' })).rejects.toThrow('to login')
})
