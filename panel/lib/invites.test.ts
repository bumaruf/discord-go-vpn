import { beforeEach, describe, expect, it, vi } from 'vitest'
import invitesFixture from '../../testdata/contracts/panel-invites.json'
import { deleteInvite, listRecentInvites } from './invites'
import { readProvisiond, writeProvisiond } from './provisiond'

vi.mock('./provisiond', () => ({
  readProvisiond: vi.fn(),
  writeProvisiond: vi.fn(),
}))

beforeEach(() => {
  vi.mocked(readProvisiond).mockReset()
  vi.mocked(writeProvisiond).mockReset().mockResolvedValue(true)
})

describe('listRecentInvites', () => {
  it('maps each invite provisiond lists', async () => {
    vi.mocked(readProvisiond).mockResolvedValue(invitesFixture)

    expect(await listRecentInvites()).toEqual([
      {
        id: '65f1a2b3c4d5e6f7a8b9c0d0',
        createdAt: new Date('2026-12-11T20:00:00Z'),
        label: 'Galera do Valheim',
        kind: 'global',
        active: true,
        code: 'SHADE-RE5T-SMNJ-H8QB',
        maxSignups: 8,
        signupCount: 4,
        expiresAt: new Date('2026-12-31T23:59:59Z'),
      },
      {
        id: '65f1a2b3c4d5e6f7a8b9c0d1',
        createdAt: new Date('2026-09-12T12:00:00Z'),
        label: 'Família',
        kind: 'global',
        active: true,
        code: 'SHADE-XR2M-KEEA-XYAN',
        maxSignups: null,
        signupCount: 12,
        expiresAt: null,
      },
      {
        id: '65f1a2b3c4d5e6f7a8b9c0d2',
        createdAt: new Date('2026-09-10T08:30:00Z'),
        label: 'notebook da ana',
        kind: 'individual',
        active: false,
        code: 'SHADE-NMEZ-RXQE-KGXG',
        maxSignups: 1,
        signupCount: 1,
        expiresAt: null,
      },
    ])
    expect(readProvisiond).toHaveBeenCalledWith('/admin/invites')
  })

  it('reads an unknown kind as individual', async () => {
    const [first] = invitesFixture.invites
    vi.mocked(readProvisiond).mockResolvedValue({ invites: [{ ...first, kind: 'family' }] })

    const [invite] = await listRecentInvites()
    expect(invite.kind).toBe('individual')
  })
})

describe('deleteInvite', () => {
  it('deletes the invite by id, escaped', async () => {
    expect(await deleteInvite('a/b')).toBe(true)
    expect(writeProvisiond).toHaveBeenCalledWith('DELETE', '/admin/invites/a%2Fb')
  })

  it('reports an invite that was already gone', async () => {
    vi.mocked(writeProvisiond).mockResolvedValue(false)
    expect(await deleteInvite('65f1a2b3c4d5e6f7a8b9c0d1')).toBe(false)
  })
})
