import { beforeEach, describe, expect, it, vi } from 'vitest'
import auditFixture from '../../testdata/contracts/panel-audit-entries.json'
import { readAudit, recordAudit, type AuditAction } from './audit'
import { readProvisiond, writeProvisiond } from './provisiond'

vi.mock('./provisiond', () => ({ readProvisiond: vi.fn(), writeProvisiond: vi.fn() }))

beforeEach(() => {
  vi.mocked(writeProvisiond).mockReset().mockResolvedValue(true)
  vi.mocked(readProvisiond).mockReset().mockResolvedValue({ entries: [] })
  vi.spyOn(console, 'error').mockImplementation(() => {})
})

describe('recordAudit', () => {
  it.each([true, false])('sends the entry with ok %s', async (ok) => {
    await recordAudit({ actorId: 'admin', action: 'revokeInvite', target: 'inv1', ok, detail: 'x' })

    expect(writeProvisiond).toHaveBeenCalledWith('POST', '/admin/audit', {
      actor_id: 'admin',
      action: 'revoke_invite',
      target: 'inv1',
      ok,
      detail: 'x',
    })
  })

  it.each<[AuditAction, string]>([
    ['createAccessKey', 'create_access_key'],
    ['reactivateInvite', 'reactivate_invite'],
    ['deleteInvite', 'delete_invite'],
  ])('stores %s as %s', async (action, stored) => {
    await recordAudit({ actorId: 'admin', action, target: 'x', ok: true, detail: '' })
    expect(vi.mocked(writeProvisiond).mock.calls[0][2]).toMatchObject({ action: stored })
  })

  it('never throws', async () => {
    vi.mocked(writeProvisiond).mockRejectedValue(new Error('down'))
    await expect(
      recordAudit({ actorId: 'admin', action: 'blockDevice', target: 'x', ok: true, detail: '' }),
    ).resolves.toBeUndefined()
  })
})

describe('readAudit', () => {
  it('reads the entries from the contract', async () => {
    vi.mocked(readProvisiond).mockResolvedValue(auditFixture)

    expect(await readAudit()).toEqual([
      {
        id: '65f1a2b3c4d5e6f7a8b9c0f2',
        at: new Date('2026-09-12T12:05:00Z'),
        actorId: '65f1a2b3c4d5e6f7a8b9c0a1',
        action: 'suspendAccount',
        target: '65f1a2b3c4d5e6f7a8b9c0a2',
        ok: true,
        detail: 'Conta suspensa',
      },
      {
        id: '65f1a2b3c4d5e6f7a8b9c0f1',
        at: new Date('2026-09-12T12:00:00Z'),
        actorId: '65f1a2b3c4d5e6f7a8b9c0a1',
        action: 'revokeInvite',
        target: '65f1a2b3c4d5e6f7a8b9c0d1',
        ok: false,
        detail: 'O servidor respondeu 503.',
      },
    ])
  })

  it('leaves out an action only a newer server knows', async () => {
    const [entry] = auditFixture.entries
    vi.mocked(readProvisiond).mockResolvedValue({ entries: [{ ...entry, action: 'fly_away' }] })
    expect(await readAudit()).toEqual([])
  })

  it('asks for everything by default', async () => {
    await readAudit()
    expect(readProvisiond).toHaveBeenCalledWith('/admin/audit')
  })

  it('sends the page and repeats the filters, with the stored action names', async () => {
    await readAudit({
      limit: 20,
      before: 'e1',
      actions: ['blockDevice', 'unblockDevice'],
      targets: ['dev 1', 'dev2'],
    })
    expect(readProvisiond).toHaveBeenCalledWith(
      '/admin/audit?limit=20&before=e1&action=block_device&action=unblock_device&target=dev+1&target=dev2',
    )
  })

  it('is null when provisiond does not answer', async () => {
    vi.mocked(readProvisiond).mockRejectedValue(new Error('down'))
    expect(await readAudit()).toBeNull()
  })
})
