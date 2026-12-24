import { revalidatePath } from 'next/cache'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createAccessKey } from './access-key-actions'

const requireAdmin = vi.hoisted(() => vi.fn())
const createOnServer = vi.hoisted(() => vi.fn())
const recordAudit = vi.hoisted(() => vi.fn())
vi.mock('next/cache', () => ({ revalidatePath: vi.fn() }))
vi.mock('@/lib/require-admin', () => ({ requireAdmin }))
vi.mock('@/lib/audit', () => ({ recordAudit }))
vi.mock('@/lib/access-keys', () => ({ createAccessKey: createOnServer }))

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
    message: 'Chave de acesso criada',
    affected: 1,
    response: { key: 'SHADE-RE5T-SMNJ-H8QB' },
  })
})

afterEach(() => {
  vi.useRealTimers()
  vi.clearAllMocks()
})

describe('createAccessKey', () => {
  it('creates a group key with a limit and a validity, and answers it', async () => {
    const result = await createAccessKey(form({ label: 'Galera', people: '8', validity: '7' }))

    expect(result).toEqual({
      ok: true,
      message: 'Chave de acesso criada',
      key: 'SHADE-RE5T-SMNJ-H8QB',
    })
    expect(createOnServer).toHaveBeenCalledWith({
      label: 'Galera',
      kind: 'global',
      maxSignups: 8,
      expiresAt: new Date('2026-12-18T20:00:00Z'),
      createdBy: 'admin',
    })
    expect(recordAudit).toHaveBeenCalledWith(
      expect.objectContaining({ action: 'createAccessKey', ok: true }),
    )
  })

  it('makes a key for one person individual', async () => {
    await createAccessKey(form({ label: 'Ana', people: '1', validity: '7' }))
    expect(createOnServer).toHaveBeenCalledWith(
      expect.objectContaining({ kind: 'individual', maxSignups: 1 }),
    )
  })

  it('makes a group key without a limit or a validity when asked to', async () => {
    await createAccessKey(form({ label: 'Família', people: 'unlimited', validity: '0' }))
    expect(createOnServer).toHaveBeenCalledWith(
      expect.objectContaining({ kind: 'global', maxSignups: null, expiresAt: null }),
    )
  })

  it('refreshes the panel only when it created the key', async () => {
    const fields = { label: 'Ana', people: '1', validity: '7' }
    createOnServer.mockResolvedValueOnce({ ok: false, error: 'O servidor não respondeu a tempo.' })
    await createAccessKey(form(fields))
    expect(revalidatePath).not.toHaveBeenCalled()

    await createAccessKey(form(fields))
    expect(revalidatePath).toHaveBeenCalledExactlyOnceWith('/dashboard', 'layout')
  })

  it.each([
    [{ label: '', people: '1', validity: '7' }, 'Dê um nome'],
    [{ label: 'x', people: '0', validity: '7' }, 'número de pessoas'],
    [{ label: 'x', people: '1001', validity: '7' }, 'número de pessoas'],
    [{ label: 'x', people: '', validity: '7' }, 'número de pessoas'],
    [{ label: 'x', people: '1', validity: '90' }, 'validade'],
  ])('refuses %o', async (fields, message) => {
    const result = await createAccessKey(form(fields))
    expect(result.ok).toBe(false)
    expect(!result.ok && result.error).toContain(message)
    expect(createOnServer).not.toHaveBeenCalled()
  })

  it('refuses without an admin session', async () => {
    requireAdmin.mockResolvedValue({ ok: false, status: 401 })
    expect(await createAccessKey(form({ label: 'x', people: '5', validity: '7' }))).toEqual({
      ok: false,
      error: 'Sem permissão.',
    })
  })
})
