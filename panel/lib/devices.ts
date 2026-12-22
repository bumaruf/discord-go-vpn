import 'server-only'

import { cache } from 'react'
import { readProvisiond } from './provisiond'

/** From the database: the stream sends only the ids. */
export interface OwnerLabels {
  invites: Record<string, string>
  /** By account id: the nickname, or the email of an account without one. */
  accounts: Record<string, string>
}

/** GET /admin/devices (testdata/contracts/panel-devices.json). */
export interface DevicesResponse {
  devices: {
    id: string
    invite_id?: string
    account_id?: string
    name: string
    os_user?: string
    last_ip?: string
    first_seen_at: string
    last_seen_at: string
    access_count: number
    /** Present while the admin has the device blocked. */
    blocked_at?: string
  }[]
  invite_labels: Record<string, string>
  /** By account id: the nickname, or the email of an account without one. */
  account_labels: Record<string, string>
}

/** Dates as ISO strings: the list is rendered by a client component. */
export interface Device {
  id: string
  inviteId?: string
  accountId?: string
  name: string
  osUser?: string
  lastIp?: string
  firstSeenAt: string
  lastSeenAt: string
  accessCount: number
  blockedAt?: string
}

export interface DeviceDirectory {
  devices: Device[]
  labels: OwnerLabels
}

/**
 * Every registered device, the most recently seen first — including the ones not connected now,
 * which hold the usage history of their leases.
 */
export async function listDevices(): Promise<DeviceDirectory> {
  const response = await readProvisiond<DevicesResponse>('/admin/devices')
  return {
    devices: response.devices.map((device) => ({
      id: device.id,
      inviteId: device.invite_id,
      accountId: device.account_id,
      name: device.name,
      osUser: device.os_user,
      lastIp: device.last_ip,
      firstSeenAt: device.first_seen_at,
      lastSeenAt: device.last_seen_at,
      accessCount: device.access_count,
      blockedAt: device.blocked_at,
    })),
    labels: { invites: response.invite_labels, accounts: response.account_labels ?? {} },
  }
}

/** `null` when the database doesn't answer. */
export const readDevices = cache(async (): Promise<DeviceDirectory | null> => {
  try {
    return await listDevices()
  } catch (error) {
    console.error('failed to read devices', error)
    return null
  }
})
