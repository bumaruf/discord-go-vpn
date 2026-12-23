import { type Db, MongoServerError } from 'mongodb'
import { describe, expect, it, vi } from 'vitest'
import { ensureIndexes } from './indexes'

type FakeCollection = {
  createIndex: ReturnType<typeof vi.fn>
  indexExists: ReturnType<typeof vi.fn>
  dropIndex: ReturnType<typeof vi.fn>
  deleteMany: ReturnType<typeof vi.fn>
}

function fakeDb({ samplesExist = true, v1IndexesExist = false, emptyDatabase = false } = {}) {
  const collections = new Map<string, FakeCollection>()
  const existing = new Set<string>()
  const database = {
    collection: vi.fn((name: string) => {
      if (!collections.has(name)) {
        if (!emptyDatabase) existing.add(name)
        collections.set(name, {
          createIndex: vi.fn(async () => void existing.add(name)),
          indexExists: vi.fn(async () => {
            if (!existing.has(name)) {
              throw new MongoServerError({
                message: `ns does not exist: test.${name}`,
                code: 26,
                codeName: 'NamespaceNotFound',
              })
            }
            return v1IndexesExist
          }),
          dropIndex: vi.fn(),
          deleteMany: vi.fn(),
        })
      }
      return collections.get(name)!
    }),
    listCollections: vi.fn(() => ({ hasNext: vi.fn(async () => samplesExist) })),
    createCollection: vi.fn(),
  }
  const indexes = (name: string) => collections.get(name)?.createIndex.mock.calls
  return { database, indexes }
}

describe('ensureIndexes', () => {
  it('creates the same indexes on the same collections', async () => {
    const { database, indexes } = fakeDb()

    const lines = await ensureIndexes(database as unknown as Db)

    expect(lines).toEqual([
      'invites.status+createdAt',
      'devices.inviteId+accountId+name+osUser (unique, case-insensitive), devices.accountId+name+osUser (case-insensitive), devices.lastSeenAt',
      'sessions.deviceId+startedAt',
      'daily_usage.identity+day, daily_usage.day',
      'audit_log.at',
      'accounts.email (unique, case-insensitive), accounts.roomName (unique where present)',
      'login_requests.expiresAt (TTL)',
      'account_sessions.accountId',
      'login_qrs.expiresAt (TTL)',
      'invites.code (unique where present)',
      'rooms.index (unique), rooms.code (unique)',
      'room_members.roomId+host (unique), room_members.roomId+accountId (unique), room_members.accountId',
      'room_events.roomId+at, room_events.at (TTL 90 days)',
      'samples (already exists)',
    ])
    expect(indexes('invites')).toEqual([
      [{ status: 1, createdAt: -1 }],
      [{ code: 1 }, { unique: true, partialFilterExpression: { code: { $exists: true } } }],
    ])
    expect(indexes('accounts')).toEqual([
      [{ email: 1 }, { unique: true, collation: { locale: 'en', strength: 2 } }],
      [{ roomName: 1 }, { unique: true, partialFilterExpression: { roomName: { $exists: true } } }],
    ])
    expect(indexes('login_requests')).toEqual([[{ expiresAt: 1 }, { expireAfterSeconds: 0 }]])
    expect(indexes('account_sessions')).toEqual([[{ accountId: 1 }]])
    expect(indexes('login_qrs')).toEqual([[{ expiresAt: 1 }, { expireAfterSeconds: 0 }]])
    expect(indexes('rooms')).toEqual([
      [{ index: 1 }, { unique: true }],
      [{ code: 1 }, { unique: true }],
    ])
    expect(indexes('room_members')).toEqual([
      [{ roomId: 1, host: 1 }, { unique: true }],
      [{ roomId: 1, accountId: 1 }, { unique: true }],
      [{ accountId: 1 }],
    ])
    expect(indexes('room_events')).toEqual([
      [{ roomId: 1, at: -1 }],
      [{ at: 1 }, { expireAfterSeconds: 90 * 24 * 60 * 60 }],
    ])
    expect(indexes('devices')).toEqual([
      [
        { inviteId: 1, accountId: 1, name: 1, osUser: 1 },
        {
          unique: true,
          collation: { locale: 'en', strength: 2 },
          name: 'device_key_v2',
        },
      ],
      [{ lastSeenAt: -1 }],
      [{ accountId: 1, name: 1, osUser: 1 }, { collation: { locale: 'en', strength: 2 } }],
    ])
    expect(indexes('sessions')).toEqual([[{ deviceId: 1, startedAt: -1 }]])
    expect(indexes('daily_usage')).toEqual([[{ identity: 1, day: -1 }], [{ day: 1 }]])
    expect(indexes('audit_log')).toEqual([[{ at: -1 }]])
    expect(database.listCollections).toHaveBeenCalledWith({ name: 'samples' })
    expect(database.createCollection).not.toHaveBeenCalled()
  })

  it('sets up a database that has none of its collections yet', async () => {
    const { database } = fakeDb({ samplesExist: false, emptyDatabase: true })

    const lines = await ensureIndexes(database as unknown as Db)

    expect(lines.at(-1)).toBe('samples (time series, TTL 48h)')
    expect(database.collection('invites').dropIndex).not.toHaveBeenCalled()
  })

  it('still fails when listing the indexes fails for another reason', async () => {
    const { database } = fakeDb()
    database
      .collection('invites')
      .indexExists.mockRejectedValueOnce(
        new MongoServerError({ message: 'not authorized', code: 13, codeName: 'Unauthorized' }),
      )

    await expect(ensureIndexes(database as unknown as Db)).rejects.toThrow(/not authorized/)
  })

  it('deletes the v1 invites and drops the indexes only v1 used', async () => {
    const { database } = fakeDb({ v1IndexesExist: true })

    await ensureIndexes(database as unknown as Db)

    const invites = database.collection('invites')
    expect(invites.deleteMany).toHaveBeenCalledExactlyOnceWith({ tokenHash: { $exists: true } })
    expect(invites.dropIndex).toHaveBeenCalledExactlyOnceWith('tokenHash_unique_when_present')
    expect(database.collection('login_requests').dropIndex).toHaveBeenCalledExactlyOnceWith(
      'linkHash_1',
    )
    expect(database.collection('devices').deleteMany).not.toHaveBeenCalled()
  })

  it('creates the samples time series with a 48h TTL when it is missing', async () => {
    const { database } = fakeDb({ samplesExist: false })

    const lines = await ensureIndexes(database as unknown as Db)

    expect(lines.at(-1)).toBe('samples (time series, TTL 48h)')
    expect(database.createCollection).toHaveBeenCalledWith('samples', {
      timeseries: { timeField: 'ts', metaField: 'meta', granularity: 'seconds' },
      expireAfterSeconds: 48 * 60 * 60,
    })
  })
})
