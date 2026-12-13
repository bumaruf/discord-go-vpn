import { describe, expect, it, vi } from 'vitest'
import devicesFixture from '../../testdata/contracts/panel-devices.json'
import { listDevices } from './devices'
import { readProvisiond } from './provisiond'

vi.mock('./provisiond', () => ({ readProvisiond: vi.fn() }))

describe('listDevices', () => {
  it('maps every device and keeps the invite and account labels', async () => {
    vi.mocked(readProvisiond).mockResolvedValue(devicesFixture)

    expect(await listDevices()).toEqual({
      devices: [
        {
          id: '66a1b2c3d4e5f6a7b8c9d0e1',
          inviteId: '65f1a2b3c4d5e6f7a8b9c0d1',
          accountId: undefined,
          name: 'DESKTOP-ANA',
          osUser: 'ana',
          lastIp: '203.0.113.7',
          firstSeenAt: '2026-09-01T10:00:00Z',
          lastSeenAt: '2026-09-12T11:59:00Z',
          accessCount: 42,
          blockedAt: '2026-09-12T12:00:00Z',
        },
        {
          id: '66a1b2c3d4e5f6a7b8c9d0e3',
          inviteId: undefined,
          accountId: '6759b1c2e4a8f3d2c1b0a999',
          name: 'PC-OTAVIO',
          osUser: 'otavio',
          lastIp: '203.0.113.9',
          firstSeenAt: '2026-12-11T20:00:00Z',
          lastSeenAt: '2026-12-11T21:00:00Z',
          accessCount: 3,
        },
        {
          id: '66a1b2c3d4e5f6a7b8c9d0e2',
          inviteId: undefined,
          accountId: undefined,
          name: '',
          osUser: undefined,
          lastIp: undefined,
          firstSeenAt: '2026-08-20T10:00:00Z',
          lastSeenAt: '2026-08-21T10:00:00Z',
          accessCount: 1,
        },
      ],
      labels: {
        invites: { '65f1a2b3c4d5e6f7a8b9c0d1': 'Família' },
        accounts: { '6759b1c2e4a8f3d2c1b0a999': 'otavio' },
      },
    })
    expect(readProvisiond).toHaveBeenCalledWith('/admin/devices')
  })
})
