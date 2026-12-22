import { describe, expect, it } from 'vitest'
import type { Device } from '@/lib/devices'
import { EMPTY_SNAPSHOT, type LivePeer } from '@/lib/live-snapshot'
import { v1Usage as usageOf, type Registry } from './v1-usage'

const NOW = Date.parse('2026-12-22T12:00:00Z')
const daysAgo = (days: number) => new Date(NOW - days * 24 * 60 * 60 * 1000).toISOString()

const v1Usage = (registry: Registry, peers: LivePeer[]) =>
  usageOf(registry, { ...EMPTY_SNAPSHOT, generated_at: new Date(NOW).toISOString(), peers })

function device(id: string, extra: Partial<Device> = {}): Device {
  return {
    id,
    name: id,
    firstSeenAt: daysAgo(90),
    lastSeenAt: daysAgo(1),
    accessCount: 1,
    ...extra,
  }
}

function peer(id: string, extra: Partial<LivePeer> = {}): LivePeer {
  return {
    id,
    label: id,
    key: id,
    ip: '10.9.0.2',
    origin: '203.0.x.x',
    down_bps: 0,
    up_bps: 0,
    rx_bytes: 0,
    tx_bytes: 0,
    online: true,
    ...extra,
  }
}

describe('v1Usage', () => {
  it('counts the v1 devices connected and in use, leaving out inactive ones and the ones of accounts', () => {
    const registry = {
      invites: 1,
      devices: [
        device('online', { inviteId: 'inv' }),
        device('offline', { inviteId: 'inv' }),
        device('old', { inviteId: 'inv', lastSeenAt: daysAgo(40) }),
        device('adopted', { inviteId: 'inv', accountId: 'acc' }),
      ],
    }
    const peers = [
      peer('l1', { device_id: 'online', invite_id: 'inv' }),
      peer('l2', { device_id: 'adopted', invite_id: 'inv' }),
    ]

    expect(v1Usage(registry, peers)).toEqual({
      exists: true,
      online: 1,
      inUse: 2,
    })
  })

  it('no longer exists without tokens and v1 devices', () => {
    const registry = { invites: 0, devices: [device('adopted', { inviteId: 'i', accountId: 'a' })] }
    expect(v1Usage(registry, [peer('l', { account_id: 'a' }), peer('orphan')]).exists).toBe(false)
  })

  it('exists for a token alone, a registered device alone or a live peer alone', () => {
    const none = { invites: 0, devices: [] }
    expect(v1Usage({ ...none, invites: 1 }, []).exists).toBe(true)
    expect(v1Usage({ ...none, devices: [device('a', { inviteId: 'i' })] }, []).exists).toBe(true)
    expect(v1Usage(none, [peer('l', { invite_id: 'i' })]).exists).toBe(true)
  })

  it('still exists when the database did not answer: nothing says v1 is gone', () => {
    expect(v1Usage({ invites: null, devices: [] }, []).exists).toBe(true)
    expect(v1Usage({ invites: 0, devices: null }, []).exists).toBe(true)
  })

  it('counts only the peers while the database is out', () => {
    const peers = [peer('l1', { invite_id: 'i' }), peer('l2', { account_id: 'a' })]
    expect(v1Usage({ invites: null, devices: null }, peers)).toMatchObject({
      online: 1,
      inUse: 1,
    })
  })
})
