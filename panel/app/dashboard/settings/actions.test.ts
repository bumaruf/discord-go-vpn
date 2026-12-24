import { beforeEach, describe, expect, it, vi } from 'vitest'
import { saveSettings } from './actions'
import type { SettingsDraft } from './settings-draft'

const requireAdmin = vi.hoisted(() => vi.fn())
const saveOnServer = vi.hoisted(() => vi.fn())
const recordAudit = vi.hoisted(() => vi.fn())
vi.mock('next/cache', () => ({ revalidatePath: vi.fn() }))
vi.mock('@/lib/require-admin', () => ({ requireAdmin }))
vi.mock('@/lib/audit', () => ({ recordAudit }))
vi.mock('@/lib/settings', () => ({ saveSettings: saveOnServer }))

const draft: SettingsDraft = {
  roomCreation: 'admins',
  roomsPerAccount: '5',
  defaultMaxMembers: '8',
  accountMaxLeases: '3',
}
const settings = {
  room_creation: 'admins',
  rooms_per_account: 5,
  default_max_members: 8,
  account_max_leases: 3,
}

beforeEach(() => {
  vi.clearAllMocks()
  requireAdmin.mockResolvedValue({ ok: true, user: { id: 'admin', role: 'admin' } })
  saveOnServer.mockResolvedValue({ ok: true, message: 'Configurações salvas', affected: 1 })
})

describe('saveSettings', () => {
  it('saves the four together and records them', async () => {
    expect((await saveSettings(draft)).ok).toBe(true)
    expect(saveOnServer).toHaveBeenCalledWith(settings)
    expect(recordAudit).toHaveBeenCalledWith({
      actorId: 'admin',
      action: 'saveSettings',
      target: 'settings',
      ok: true,
      detail: JSON.stringify(settings),
    })
  })

  it('refuses a number out of its range without calling the server', async () => {
    expect((await saveSettings({ ...draft, roomsPerAccount: '255' })).ok).toBe(false)
    expect(saveOnServer).not.toHaveBeenCalled()
  })

  it('records a failure with its reason', async () => {
    saveOnServer.mockResolvedValue({ ok: false, error: 'O servidor não respondeu a tempo.' })
    expect((await saveSettings(draft)).ok).toBe(false)
    expect(recordAudit).toHaveBeenCalledWith(
      expect.objectContaining({ ok: false, detail: 'O servidor não respondeu a tempo.' }),
    )
  })

  it('refuses without an admin session', async () => {
    requireAdmin.mockResolvedValue({ ok: false, status: 403 })
    expect(await saveSettings(draft)).toEqual({ ok: false, error: 'Sem permissão.' })
    expect(saveOnServer).not.toHaveBeenCalled()
  })
})
