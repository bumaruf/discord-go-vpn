import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { setAccountRole, suspendAccount } from './actions'

const requireAdmin = vi.hoisted(() => vi.fn())
const setAccountSuspended = vi.hoisted(() => vi.fn())
const setRoleOnServer = vi.hoisted(() => vi.fn())
const recordAudit = vi.hoisted(() => vi.fn())
const revalidatePath = vi.hoisted(() => vi.fn())
vi.mock('next/cache', () => ({ revalidatePath }))
vi.mock('@/lib/require-admin', () => ({ requireAdmin }))
vi.mock('@/lib/audit', () => ({ recordAudit }))
vi.mock('@/lib/accounts', () => ({ setAccountSuspended, setAccountRole: setRoleOnServer }))

beforeEach(() => {
  requireAdmin.mockResolvedValue({ ok: true, user: { id: 'admin', role: 'admin' } })
  setAccountSuspended.mockResolvedValue({ ok: true, message: 'Conta suspensa', affected: 2 })
  setRoleOnServer.mockResolvedValue({ ok: true, message: 'Papel alterado', affected: 1 })
})

afterEach(() => {
  vi.resetAllMocks()
})

describe('suspendAccount', () => {
  it('suspends, records how many connections dropped and refreshes every page', async () => {
    expect(await suspendAccount('a1', true)).toEqual({ ok: true, message: 'Conta suspensa' })
    expect(setAccountSuspended).toHaveBeenCalledWith('a1', true)
    expect(recordAudit).toHaveBeenCalledWith({
      actorId: 'admin',
      action: 'suspendAccount',
      target: 'a1',
      ok: true,
      detail: 'disconnected 2',
    })
    expect(revalidatePath).toHaveBeenCalledWith('/dashboard', 'layout')
  })

  it('reactivates, which drops nothing', async () => {
    setAccountSuspended.mockResolvedValue({ ok: true, message: 'Conta reativada', affected: 0 })
    await suspendAccount('a1', false)
    expect(recordAudit).toHaveBeenCalledWith(
      expect.objectContaining({ action: 'reactivateAccount', detail: 'Conta reativada' }),
    )
  })

  it('records a failure with its error, and shows it in the history', async () => {
    const failure = { ok: false, error: 'O servidor não respondeu a tempo.' }
    setAccountSuspended.mockResolvedValue(failure)
    expect(await suspendAccount('a1', true)).toEqual(failure)
    expect(recordAudit).toHaveBeenCalledWith(
      expect.objectContaining({ ok: false, detail: failure.error }),
    )
    expect(revalidatePath).toHaveBeenCalled()
  })

  it('refuses to suspend yourself, or without an admin session', async () => {
    expect((await suspendAccount('admin', true)).ok).toBe(false)
    requireAdmin.mockResolvedValue({ ok: false, status: 401 })
    expect(await suspendAccount('a1', true)).toEqual({ ok: false, error: 'Sem permissão.' })
    expect(setAccountSuspended).not.toHaveBeenCalled()
  })
})

describe('setAccountRole', () => {
  it('changes the role, records it and refreshes every page', async () => {
    expect(await setAccountRole('a1', 'admin')).toEqual({ ok: true, message: 'Papel alterado' })
    expect(recordAudit).toHaveBeenCalledWith(
      expect.objectContaining({ action: 'setAccountRole', target: 'a1', detail: 'admin' }),
    )
    expect(revalidatePath).toHaveBeenCalledWith('/dashboard', 'layout')
  })

  it('refuses to take your own role, or without an admin session', async () => {
    expect((await setAccountRole('admin', 'user')).ok).toBe(false)
    requireAdmin.mockResolvedValue({ ok: false, status: 403 })
    expect(await setAccountRole('a1', 'admin')).toEqual({ ok: false, error: 'Sem permissão.' })
    expect(setRoleOnServer).not.toHaveBeenCalled()
  })
})
