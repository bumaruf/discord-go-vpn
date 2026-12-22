import { beforeEach, describe, expect, it, vi } from 'vitest'
import invitesFixture from '../../testdata/contracts/panel-invites.json'
import {
  deleteInvite,
  insertInvite,
  listRecentInvites,
  setInviteMaxLeases,
  v1Invites,
} from './invites'
import { actOnProvisiond, readProvisiond, writeProvisiond } from './provisiond'

vi.mock('./provisiond', () => ({
  actOnProvisiond: vi.fn(),
  readProvisiond: vi.fn(),
  writeProvisiond: vi.fn(),
}))

beforeEach(() => {
  vi.mocked(readProvisiond).mockReset()
  vi.mocked(writeProvisiond).mockReset().mockResolvedValue(true)
  vi.mocked(actOnProvisiond)
    .mockReset()
    .mockResolvedValue({
      ok: true,
      message: 'Convite criado',
      affected: 1,
      response: { ok: true, message: 'Convite criado', affected: 1, executed_at: '' },
    })
})

describe('listRecentInvites', () => {
  it('maps each invite provisiond lists', async () => {
    vi.mocked(readProvisiond).mockResolvedValue(invitesFixture)

    expect(await listRecentInvites()).toEqual([
      {
        id: '65f1a2b3c4d5e6f7a8b9c0d0',
        label: 'Galera do Valheim',
        kind: 'global',
        prefix: '',
        active: true,
        createdAt: new Date('2026-12-11T20:00:00Z'),
        maxLeases: null,
        deviceCount: 0,
        code: 'SHADE-RE5T-SMNJ-H8QB',
        maxSignups: 8,
        signupCount: 4,
        expiresAt: new Date('2026-12-31T23:59:59Z'),
      },
      {
        id: '65f1a2b3c4d5e6f7a8b9c0d1',
        label: 'Família',
        kind: 'global',
        prefix: 'vpn_ab12',
        active: true,
        createdAt: new Date('2026-09-12T12:00:00Z'),
        maxLeases: 5,
        deviceCount: 3,
        code: null,
        maxSignups: null,
        signupCount: 0,
        expiresAt: null,
      },
      {
        id: '65f1a2b3c4d5e6f7a8b9c0d2',
        label: 'notebook da ana',
        kind: 'individual',
        prefix: 'vpn_cd34',
        active: false,
        createdAt: new Date('2026-09-10T08:30:00Z'),
        maxLeases: null,
        deviceCount: 0,
        code: null,
        maxSignups: null,
        signupCount: 0,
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

describe('insertInvite', () => {
  const invite = {
    label: 'Família',
    kind: 'global' as const,
    tokenHash: 'hash',
    prefix: 'vpn_ab12',
    createdBy: 'admin',
  }

  it('sends the invite without a cap when it has none', async () => {
    await insertInvite({ ...invite, maxLeases: null })

    expect(actOnProvisiond).toHaveBeenCalledWith('POST', '/admin/invites', {
      label: 'Família',
      kind: 'global',
      token_hash: 'hash',
      prefix: 'vpn_ab12',
      created_by: 'admin',
    })
  })

  it('sends the cap when there is one', async () => {
    await insertInvite({ ...invite, maxLeases: 5 })
    expect(vi.mocked(actOnProvisiond).mock.calls[0][2]).toMatchObject({ max_leases: 5 })
  })

  it("passes on the server's refusal", async () => {
    vi.mocked(actOnProvisiond).mockResolvedValue({ ok: false, error: 'mande um link de cadastro' })
    expect(await insertInvite({ ...invite, maxLeases: null })).toEqual({
      ok: false,
      error: 'mande um link de cadastro',
    })
  })
})

describe('setInviteMaxLeases', () => {
  it.each([5, null])('sends %j as the cap', async (cap) => {
    expect(await setInviteMaxLeases('65f1a2b3c4d5e6f7a8b9c0d1', cap)).toBe(true)
    expect(writeProvisiond).toHaveBeenCalledWith(
      'PUT',
      '/admin/invites/65f1a2b3c4d5e6f7a8b9c0d1/max-leases',
      { max_leases: cap },
    )
  })

  it('reports a missing invite', async () => {
    vi.mocked(writeProvisiond).mockResolvedValue(false)
    expect(await setInviteMaxLeases('gone', 5)).toBe(false)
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

describe('v1Invites', () => {
  it('leaves out the access keys, which have a code', async () => {
    vi.mocked(readProvisiond).mockResolvedValue(invitesFixture)

    const labels = v1Invites(await listRecentInvites()).map((invite) => invite.label)
    expect(labels).toEqual(['Família', 'notebook da ana'])
  })
})
