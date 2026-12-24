import 'server-only'

import type { AccountDirectory } from './account-view'
import { listAccounts } from './accounts'
import { listDevices } from './devices'
import { listRooms, type Room } from './rooms'

/** `null` when the database doesn't answer. */
export async function readDirectory(): Promise<AccountDirectory | null> {
  try {
    const [accounts, { devices }, rooms] = await Promise.all([
      listAccounts(),
      listDevices(),
      readRooms(),
    ])
    return { accounts, devices, rooms }
  } catch (error) {
    console.error('failed to read the account directory', error)
    return null
  }
}

/** A server without the rooms' interface refuses the route, and its accounts still have to show. */
async function readRooms(): Promise<Room[] | null> {
  try {
    return await listRooms()
  } catch (error) {
    console.error('failed to list rooms', error)
    return null
  }
}
