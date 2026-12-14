import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createSignupLink } from './signup-actions'

const requireAdmin = vi.hoisted(() => vi.fn())
const createOnServer = vi.hoisted(() => vi.fn())
const recordAudit = vi.hoisted(() => vi.fn())
vi.mock('@/lib/require-admin', () => ({ requireAdmin }))
vi.mock('@/lib/audit', () => ({ recordAudit }))
vi.mock('@/lib/request-origin', () => ({ requestOrigin: async () => 'https://vpn.example.com' }))
vi.mock('@/lib/signup-links', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/signup-links')>()),
  createSignupLink: createOnServer,
}))

function form(fields: Record<string, string>) {
  const data = new FormData()
  for (const [key, value] of Object.entries(fields)) data.set(key, value)
  return data
}

beforeEach(() => {
  vi.useFakeTimers()
  vi.setSystemTime(new Date('2026-12-11T20:00:00Z'))
  requireAdmin.mockResolvedValue({ ok: true, user: { id: 'admin', role: 'admin', name: 'Admin' } })
  createOnServer.mockResolvedValue({
    ok: true,
    message: 'Convite criado',
    affected: 1,
    response: { code: 'k7qm4xa2pz' },
  })
})

afterEach(() => {
  vi.useRealTimers()
  vi.clearAllMocks()
})

describe('createSignupLink', () => {
  it('creates a group link with a limit and a validity, and answers its page', async () => {
    const result = await createSignupLink(
      form({ label: 'Galera', kind: 'global', maxSignups: '8', validity: '7' }),
    )

    expect(result).toEqual({
      ok: true,
      message: 'Link de convite criado',
      url: 'https://vpn.example.com/i/k7qm4xa2pz',
    })
    expect(createOnServer).toHaveBeenCalledWith({
      label: 'Galera',
      kind: 'global',
      maxSignups: 8,
      expiresAt: new Date('2026-12-18T20:00:00Z'),
      createdBy: 'admin',
    })
    expect(recordAudit).toHaveBeenCalledWith(
      expect.objectContaining({ action: 'createSignupLink', ok: true }),
    )
  })

  it('leaves the limit and the validity out when empty', async () => {
    await createSignupLink(form({ label: 'Ana', kind: 'individual', validity: '0' }))
    expect(createOnServer).toHaveBeenCalledWith(
      expect.objectContaining({ maxSignups: null, expiresAt: null }),
    )
  })

  it.each([
    [{ label: '', kind: 'global' }, 'Dê um nome'],
    [{ label: 'x', kind: 'family' }, 'individual ou de grupo'],
    [{ label: 'x', kind: 'global', maxSignups: '0' }, 'limite de cadastros'],
  ])('refuses %o', async (fields, message) => {
    const result = await createSignupLink(form(fields))
    expect(result.ok).toBe(false)
    expect(!result.ok && result.error).toContain(message)
    expect(createOnServer).not.toHaveBeenCalled()
  })

  it('refuses without an admin session', async () => {
    requireAdmin.mockResolvedValue({ ok: false, status: 401 })
    expect(await createSignupLink(form({ label: 'x', kind: 'global' }))).toEqual({
      ok: false,
      error: 'Sem permissão.',
    })
  })
})
