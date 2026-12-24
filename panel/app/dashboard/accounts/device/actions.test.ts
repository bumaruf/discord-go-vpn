import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { blockDevice, unblockDevice } from './actions'

const requireAdmin = vi.hoisted(() => vi.fn())
const blockDeviceOnServer = vi.hoisted(() => vi.fn())
const unblockDeviceOnServer = vi.hoisted(() => vi.fn())
const recordAudit = vi.hoisted(() => vi.fn())
const revalidatePath = vi.hoisted(() => vi.fn())
vi.mock('next/cache', () => ({ revalidatePath }))
vi.mock('@/lib/require-admin', () => ({ requireAdmin }))
vi.mock('@/lib/audit', () => ({ recordAudit }))
vi.mock('@/lib/provisiond', () => ({ blockDeviceOnServer, unblockDeviceOnServer }))

beforeEach(() => {
  requireAdmin.mockResolvedValue({ ok: true, user: { id: 'admin', role: 'admin' } })
  blockDeviceOnServer.mockResolvedValue({ ok: true, message: 'Dispositivo bloqueado', affected: 1 })
  unblockDeviceOnServer.mockResolvedValue({
    ok: true,
    message: 'Dispositivo desbloqueado',
    affected: 0,
  })
})

afterEach(() => {
  vi.resetAllMocks()
})

it('blocks, records how many connections dropped and refreshes every page', async () => {
  expect(await blockDevice('d1')).toMatchObject({ ok: true, message: 'Dispositivo bloqueado' })
  expect(recordAudit).toHaveBeenCalledWith({
    actorId: 'admin',
    action: 'blockDevice',
    target: 'd1',
    ok: true,
    detail: 'disconnected 1',
  })
  expect(revalidatePath).toHaveBeenCalledWith('/dashboard', 'layout')
})

it('unblocks, which drops nothing', async () => {
  await unblockDevice('d1')
  expect(recordAudit).toHaveBeenCalledWith(
    expect.objectContaining({ action: 'unblockDevice', detail: 'Dispositivo desbloqueado' }),
  )
})

it('records a failure with its error', async () => {
  const failure = { ok: false, error: 'dispositivo não encontrado' }
  blockDeviceOnServer.mockResolvedValue(failure)
  expect(await blockDevice('d1')).toEqual(failure)
  expect(recordAudit).toHaveBeenCalledWith(
    expect.objectContaining({ ok: false, detail: failure.error }),
  )
})

it('refuses without an admin session', async () => {
  requireAdmin.mockResolvedValue({ ok: false, status: 401 })
  expect(await blockDevice('d1')).toEqual({ ok: false, error: 'Sem permissão.' })
  expect(blockDeviceOnServer).not.toHaveBeenCalled()
})
