import { beforeEach, describe, expect, it, vi } from 'vitest'
import { deleteRoom } from './actions'

const requireAdmin = vi.hoisted(() => vi.fn())
const deleteOnServer = vi.hoisted(() => vi.fn())
const recordAudit = vi.hoisted(() => vi.fn())
vi.mock('next/cache', () => ({ revalidatePath: vi.fn() }))
vi.mock('@/lib/require-admin', () => ({ requireAdmin }))
vi.mock('@/lib/audit', () => ({ recordAudit }))
vi.mock('@/lib/rooms', () => ({ deleteRoom: deleteOnServer }))

beforeEach(() => {
  vi.clearAllMocks()
  requireAdmin.mockResolvedValue({ ok: true, user: { id: 'admin', role: 'admin' } })
  deleteOnServer.mockResolvedValue({ ok: true, message: 'Sala apagada', affected: 1 })
})

describe('deleteRoom', () => {
  it('deletes the room and records it by name', async () => {
    expect(await deleteRoom('r1', 'Valheim')).toEqual({
      ok: true,
      message: 'Sala Valheim apagada',
    })
    expect(deleteOnServer).toHaveBeenCalledWith('r1')
    expect(recordAudit).toHaveBeenCalledWith({
      actorId: 'admin',
      action: 'deleteRoom',
      target: 'Valheim',
      ok: true,
      detail: 'Sala apagada',
    })
  })

  it('records a failure with its reason', async () => {
    deleteOnServer.mockResolvedValue({ ok: false, error: 'essa sala não existe mais' })
    expect((await deleteRoom('r1', 'Valheim')).ok).toBe(false)
    expect(recordAudit).toHaveBeenCalledWith(
      expect.objectContaining({ ok: false, detail: 'essa sala não existe mais' }),
    )
  })

  it('refuses without an admin session', async () => {
    requireAdmin.mockResolvedValue({ ok: false, status: 401 })
    expect(await deleteRoom('r1', 'Valheim')).toEqual({ ok: false, error: 'Sem permissão.' })
    expect(deleteOnServer).not.toHaveBeenCalled()
  })
})
