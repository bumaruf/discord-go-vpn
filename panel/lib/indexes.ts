import type { CollationOptions, Collection, Db } from 'mongodb'
import { COLLECTION, FIELD } from './mongo-names'

const SAMPLES_TTL_SECONDS = 48 * 60 * 60
const DUPLICATE_KEY = 11000
const NAMESPACE_NOT_FOUND = 26

/** Case-insensitive, like the queries provisiond's `deviceCollation` sends. */
const DEVICE_COLLATION: CollationOptions = { locale: 'en', strength: 2 }
const DEVICE_KEY_INDEX = 'device_key_v2'
/** The indexes this one replaced: the case-sensitive one, then the one without accounts. */
const OLD_DEVICE_KEY_INDEXES = [
  `${FIELD.inviteId}_1_${FIELD.name}_1_${FIELD.osUser}_1`,
  'device_key_case_insensitive',
]
const TOKEN_HASH_INDEX = 'tokenHash_unique_when_present'
const OLD_TOKEN_HASH_INDEX = `${FIELD.tokenHash}_1`

/** Case-insensitive, like the queries provisiond's `accountCollation` sends. */
const ACCOUNT_COLLATION: CollationOptions = { locale: 'en', strength: 2 }

const ROOM_EVENTS_TTL_SECONDS = 90 * 24 * 60 * 60

/** Idempotent, so `npm run setup` can run again; returns the lines the script prints. */
export async function ensureIndexes(db: Db): Promise<string[]> {
  const { invites, devices, sessions, dailyUsage, auditLog } = COLLECTION
  const { accounts, loginRequests, accountSessions, loginQrs, rooms, roomMembers, roomEvents } =
    COLLECTION
  const done: string[] = []

  // provisiond looks legacy invites up by hash on every lease request; access keys have none.
  await ensureTokenHashIndex(db)
  await db.collection(invites).createIndex({ [FIELD.status]: 1, [FIELD.createdAt]: -1 })
  done.push(
    `${invites}.${FIELD.tokenHash} (unique where present), ${invites}.${FIELD.status}+${FIELD.createdAt}`,
  )

  await ensureDeviceKeyIndex(db)
  await db.collection(devices).createIndex({ [FIELD.lastSeenAt]: -1 })
  // provisiond looks an account's devices up without an invite, which the unique index starts with.
  await db
    .collection(devices)
    .createIndex(
      { [FIELD.accountId]: 1, [FIELD.name]: 1, [FIELD.osUser]: 1 },
      { collation: DEVICE_COLLATION },
    )
  done.push(
    `${devices}.${FIELD.inviteId}+${FIELD.accountId}+${FIELD.name}+${FIELD.osUser} (unique, case-insensitive), ${devices}.${FIELD.accountId}+${FIELD.name}+${FIELD.osUser} (case-insensitive), ${devices}.${FIELD.lastSeenAt}`,
  )

  // npm run merge-devices moves sessions by device.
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

  // Expired login requests go away on their own; a link is looked up by its hash.
  await db
    .collection(loginRequests)
    .createIndex({ [FIELD.expiresAt]: 1 }, { expireAfterSeconds: 0 })
  await db.collection(loginRequests).createIndex({ [FIELD.linkHash]: 1 }, { unique: true })
  done.push(
    `${loginRequests}.${FIELD.expiresAt} (TTL), ${loginRequests}.${FIELD.linkHash} (unique)`,
  )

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

/**
 * Unique because simultaneous leases from one computer would otherwise create two devices; the
 * account is part of the key, since account devices have no invite. The indexes it replaces are
 * dropped only once this one exists, so the devices are never left without one.
 */
async function ensureDeviceKeyIndex(db: Db): Promise<void> {
  const devices = db.collection(COLLECTION.devices)

  try {
    await devices.createIndex(
      { [FIELD.inviteId]: 1, [FIELD.accountId]: 1, [FIELD.name]: 1, [FIELD.osUser]: 1 },
      { unique: true, collation: DEVICE_COLLATION, name: DEVICE_KEY_INDEX },
    )
  } catch (error) {
    if (!hasCode(error, DUPLICATE_KEY)) throw error
    throw new Error(
      'devices differing only in case share a key: run npm run merge-devices, then setup again',
    )
  }

  for (const old of OLD_DEVICE_KEY_INDEXES) await dropIndexIfPresent(devices, old)
}

/**
 * Access keys have no tokenHash, and a plain unique index would let only one of them exist. Two
 * indexes on the same key can't differ only in their filter, so the old one goes first.
 */
async function ensureTokenHashIndex(db: Db): Promise<void> {
  const invites = db.collection(COLLECTION.invites)
  await dropIndexIfPresent(invites, OLD_TOKEN_HASH_INDEX)
  await invites.createIndex(
    { [FIELD.tokenHash]: 1 },
    {
      unique: true,
      partialFilterExpression: { [FIELD.tokenHash]: { $exists: true } },
      name: TOKEN_HASH_INDEX,
    },
  )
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
