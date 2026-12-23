import type { CollationOptions, Collection, Db } from 'mongodb'
import { COLLECTION, FIELD } from './mongo-names'

const SAMPLES_TTL_SECONDS = 48 * 60 * 60
const NAMESPACE_NOT_FOUND = 26

/** Case-insensitive, like the queries provisiond's `deviceCollation` sends. */
const DEVICE_COLLATION: CollationOptions = { locale: 'en', strength: 2 }
const DEVICE_KEY_INDEX = 'device_key_v2'
/** Case-insensitive, like the queries provisiond's `accountCollation` sends. */
const ACCOUNT_COLLATION: CollationOptions = { locale: 'en', strength: 2 }

const ROOM_EVENTS_TTL_SECONDS = 90 * 24 * 60 * 60

/** Idempotent, so `npm run setup` can run again; returns the lines the script prints. */
export async function ensureIndexes(db: Db): Promise<string[]> {
  const { invites, devices, sessions, dailyUsage, auditLog } = COLLECTION
  const { accounts, loginRequests, accountSessions, loginQrs, rooms, roomMembers, roomEvents } =
    COLLECTION
  const done: string[] = []

  await dropV1(db)
  await db.collection(invites).createIndex({ [FIELD.status]: 1, [FIELD.createdAt]: -1 })
  done.push(`${invites}.${FIELD.status}+${FIELD.createdAt}`)

  await ensureDeviceKeyIndex(db)
  await db.collection(devices).createIndex({ [FIELD.lastSeenAt]: -1 })
  // The unique index starts with the invite v1 devices have, so it can't serve the lookups.
  await db
    .collection(devices)
    .createIndex(
      { [FIELD.accountId]: 1, [FIELD.name]: 1, [FIELD.osUser]: 1 },
      { collation: DEVICE_COLLATION },
    )
  done.push(
    `${devices}.${FIELD.inviteId}+${FIELD.accountId}+${FIELD.name}+${FIELD.osUser} (unique, case-insensitive), ${devices}.${FIELD.accountId}+${FIELD.name}+${FIELD.osUser} (case-insensitive), ${devices}.${FIELD.lastSeenAt}`,
  )

  await db.collection(sessions).createIndex({ [FIELD.deviceId]: 1, [FIELD.startedAt]: -1 })
  done.push(`${sessions}.${FIELD.deviceId}+${FIELD.startedAt}`)

  await db.collection(dailyUsage).createIndex({ [FIELD.identity]: 1, [FIELD.day]: -1 })
  await db.collection(dailyUsage).createIndex({ [FIELD.day]: 1 })
  done.push(`${dailyUsage}.${FIELD.identity}+${FIELD.day}, ${dailyUsage}.${FIELD.day}`)

  await db.collection(auditLog).createIndex({ [FIELD.at]: -1 })
  done.push(`${auditLog}.${FIELD.at}`)

  await db
    .collection(accounts)
    .createIndex({ [FIELD.email]: 1 }, { unique: true, collation: ACCOUNT_COLLATION })
  // Unique so nickname.shade leads to one person whatever rooms they share.
  await db
    .collection(accounts)
    .createIndex(
      { [FIELD.roomName]: 1 },
      { unique: true, partialFilterExpression: { [FIELD.roomName]: { $exists: true } } },
    )
  done.push(
    `${accounts}.${FIELD.email} (unique, case-insensitive), ${accounts}.${FIELD.roomName} (unique where present)`,
  )

  // Expired login requests go away on their own.
  await db
    .collection(loginRequests)
    .createIndex({ [FIELD.expiresAt]: 1 }, { expireAfterSeconds: 0 })
  done.push(`${loginRequests}.${FIELD.expiresAt} (TTL)`)

  await db.collection(accountSessions).createIndex({ [FIELD.accountId]: 1 })
  done.push(`${accountSessions}.${FIELD.accountId}`)

  // Expired login QRs go away on their own; provisiond finds one by its hash, the _id.
  await db.collection(loginQrs).createIndex({ [FIELD.expiresAt]: 1 }, { expireAfterSeconds: 0 })
  done.push(`${loginQrs}.${FIELD.expiresAt} (TTL)`)

  // Only invites made as access keys have a code.
  await db
    .collection(invites)
    .createIndex(
      { [FIELD.code]: 1 },
      { unique: true, partialFilterExpression: { [FIELD.code]: { $exists: true } } },
    )
  done.push(`${invites}.${FIELD.code} (unique where present)`)

  // Unique so two rooms created at once can't share a network or a code.
  await db.collection(rooms).createIndex({ [FIELD.index]: 1 }, { unique: true })
  await db.collection(rooms).createIndex({ [FIELD.code]: 1 }, { unique: true })
  done.push(`${rooms}.${FIELD.index} (unique), ${rooms}.${FIELD.code} (unique)`)

  // Unique so two members joining at once can't share an address.
  await db
    .collection(roomMembers)
    .createIndex({ [FIELD.roomId]: 1, [FIELD.host]: 1 }, { unique: true })
  await db
    .collection(roomMembers)
    .createIndex({ [FIELD.roomId]: 1, [FIELD.accountId]: 1 }, { unique: true })
  await db.collection(roomMembers).createIndex({ [FIELD.accountId]: 1 })
  done.push(
    `${roomMembers}.${FIELD.roomId}+${FIELD.host} (unique), ${roomMembers}.${FIELD.roomId}+${FIELD.accountId} (unique), ${roomMembers}.${FIELD.accountId}`,
  )

  // The app's activity feed only shows recent events.
  await db.collection(roomEvents).createIndex({ [FIELD.roomId]: 1, [FIELD.at]: -1 })
  await db
    .collection(roomEvents)
    .createIndex({ [FIELD.at]: 1 }, { expireAfterSeconds: ROOM_EVENTS_TTL_SECONDS })
  done.push(`${roomEvents}.${FIELD.roomId}+${FIELD.at}, ${roomEvents}.${FIELD.at} (TTL 90 days)`)

  done.push(await ensureSamplesCollection(db))
  return done
}

/** Unique because simultaneous leases from one computer would otherwise create two devices. */
async function ensureDeviceKeyIndex(db: Db): Promise<void> {
  await db
    .collection(COLLECTION.devices)
    .createIndex(
      { [FIELD.inviteId]: 1, [FIELD.accountId]: 1, [FIELD.name]: 1, [FIELD.osUser]: 1 },
      { unique: true, collation: DEVICE_COLLATION, name: DEVICE_KEY_INDEX },
    )
}

/**
 * What v1 left that would get in the way: its invites, which open nothing anymore, their index, and
 * the unique one on a login link's hash, which a request no longer has. Its devices and their usage
 * stay. Nothing is left to do after the first run.
 */
async function dropV1(db: Db): Promise<void> {
  const invites = db.collection(COLLECTION.invites)
  await invites.deleteMany({ tokenHash: { $exists: true } })
  await dropIndexIfPresent(invites, 'tokenHash_unique_when_present')
  await dropIndexIfPresent(db.collection(COLLECTION.loginRequests), 'linkHash_1')
}

/** Listing the indexes of a collection that doesn't exist yet, as on a new database, fails. */
async function dropIndexIfPresent(collection: Collection, name: string): Promise<void> {
  try {
    if (!(await collection.indexExists(name))) return
  } catch (error) {
    if (hasCode(error, NAMESPACE_NOT_FOUND)) return
    throw error
  }
  await collection.dropIndex(name)
}

function hasCode(error: unknown, code: number): boolean {
  return typeof error === 'object' && error !== null && 'code' in error && error.code === code
}

/**
 * A time series compresses the thousands of small daily samples that a regular collection would
 * index one by one. Its documents can't be updated, which samples never need.
 */
async function ensureSamplesCollection(db: Db): Promise<string> {
  const { samples } = COLLECTION
  const exists = await db.listCollections({ name: samples }).hasNext()
  if (exists) return `${samples} (already exists)`

  await db.createCollection(samples, {
    timeseries: {
      timeField: FIELD.timestamp,
      metaField: FIELD.meta,
      granularity: 'seconds',
    },
    expireAfterSeconds: SAMPLES_TTL_SECONDS,
  })
  return `${samples} (time series, TTL 48h)`
}
