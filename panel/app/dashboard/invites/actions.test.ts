import { revalidatePath } from 'next/cache'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { deleteInvite, reactivateInvite, revokeInvite } from './actions'

const requireAdmin = vi.hoisted(() => vi.fn())
const deleteInviteRecord = vi.hoisted(() => vi.fn())
const revokeInviteOnServer = vi.hoisted(() => vi.fn())
const reactivateInviteOnServer = vi.hoisted(() => vi.fn())
const recordAudit = vi.hoisted(() => vi.fn())
vi.mock('next/cache', () => ({ revalidatePath: vi.fn() }))
vi.mock('@/lib/require-admin', () => ({ requireAdmin }))
vi.mock('@/lib/invites', () => ({ deleteInvite: deleteInviteRecord }))
vi.mock('@/lib/provisiond', () => ({ revokeInviteOnServer, reactivateInviteOnServer }))
vi.mock('@/lib/audit', () => ({ recordAudit }))

beforeEach(() => {
  requireAdmin.mockResolvedValue({ ok: true, user: { id: 'admin', role: 'admin', name: 'Admin' } })
  revokeInviteOnServer.mockResolvedValue({ ok: true, message: 'ok', affected: 2 })
  reactivateInviteOnServer.mockResolvedValue({ ok: true, message: 'ok', affected: 0 })
  deleteInviteRecord.mockResolvedValue(true)
})

afterEach(() => vi.clearAllMocks())

describe('revokeInvite and reactivateInvite', () => {
  it('revokes an invite on provisiond', async () => {
    const result = await revokeInvite('invite-1')

    expect(result).toEqual({ ok: true, message: 'Chave revogada' })
    expect(revokeInviteOnServer).toHaveBeenCalledWith('invite-1')
  })

  it('reactivates an invite on provisiond', async () => {
    expect(await reactivateInvite('invite-1')).toEqual({ ok: true, message: 'Chave reativada' })
    expect(reactivateInviteOnServer).toHaveBeenCalledWith('invite-1')
  })

  it('answers "Sem permissão." to a caller who is not the admin', async () => {
    requireAdmin.mockResolvedValue({ ok: false, status: 401 })

    expect(await revokeInvite('invite-1')).toEqual({ ok: false, error: 'Sem permissão.' })
    expect(revokeInviteOnServer).not.toHaveBeenCalled()
  })
})

// The accounts page names the key each account came from.
describe('revalidation', () => {
  it.each([
    ['revokeInvite', () => revokeInvite('inv1')],
    ['reactivateInvite', () => reactivateInvite('inv1')],
    ['deleteInvite', () => deleteInvite('inv1', 'Primos')],
  ])('refreshes every page of the panel after %s', async (_name, action) => {
    await action()
    expect(revalidatePath).toHaveBeenCalledExactlyOnceWith('/dashboard', 'layout')
  })
})

describe('deleteInvite', () => {
  it('revokes on provisiond before deleting the record', async () => {
    const result = await deleteInvite('invite-1', 'Primos')

    expect(result).toEqual({ ok: true, message: 'Chave excluída' })
    expect(revokeInviteOnServer).toHaveBeenCalledWith('invite-1')
    expect(deleteInviteRecord).toHaveBeenCalledWith('invite-1')
    expect(revokeInviteOnServer.mock.invocationCallOrder[0]).toBeLessThan(
      deleteInviteRecord.mock.invocationCallOrder[0],
    )
    expect(recordAudit).toHaveBeenCalledWith(
      expect.objectContaining({
        action: 'deleteInvite',
        target: 'invite-1',
        ok: true,
        detail: 'deleted Primos',
      }),
    )
  })

  it('keeps the record when provisiond could not revoke it', async () => {
    revokeInviteOnServer.mockResolvedValue({
      ok: false,
      error: 'O servidor não respondeu a tempo.',
    })

    expect(await deleteInvite('invite-1', 'Primos')).toEqual({
      ok: false,
      error: 'O servidor não respondeu a tempo.',
    })
    expect(deleteInviteRecord).not.toHaveBeenCalled()
    expect(recordAudit).toHaveBeenCalledWith(expect.objectContaining({ ok: false }))
  })

  it('records and shows that the key was revoked but not deleted', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => {})
    deleteInviteRecord.mockRejectedValue(new Error('provisiond answered 500'))
    const error = 'Revoguei, mas não consegui excluir. Tente de novo.'

    expect(await deleteInvite('invite-1', 'Primos')).toEqual({ ok: false, error })
    expect(recordAudit).toHaveBeenCalledWith(
      expect.objectContaining({ action: 'deleteInvite', ok: false, detail: error }),
    )
    expect(revalidatePath).toHaveBeenCalledWith('/dashboard', 'layout')
  })

  it('reports an invite that was already gone', async () => {
    deleteInviteRecord.mockResolvedValue(false)

    expect(await deleteInvite('invite-1', 'Primos')).toEqual({
      ok: false,
      error: 'A chave já tinha sido excluída.',
    })
    expect(recordAudit).toHaveBeenCalledWith(
      expect.objectContaining({ ok: false, detail: 'A chave já tinha sido excluída.' }),
    )
  })

  it('answers "Sem permissão." to a caller who is not the admin', async () => {
    requireAdmin.mockResolvedValue({ ok: false, status: 401 })

    expect(await deleteInvite('invite-1', 'Primos')).toEqual({ ok: false, error: 'Sem permissão.' })
    expect(revokeInviteOnServer).not.toHaveBeenCalled()
  })
})
