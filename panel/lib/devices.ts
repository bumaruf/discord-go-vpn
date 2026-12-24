import 'server-only'

import { readProvisiond } from './provisiond'

/**
 * By account id: the nickname, or the email of an account without one. From the database: the
 * stream sends only the ids.
 */
export type AccountLabels = Record<string, string>

/** GET /admin/devices (testdata/contracts/panel-devices.json). */
export interface DevicesResponse {
  devices: {
    id: string
    account_id: string
    name: string
    os_user?: string
    /** Absent when the last access came from a client that doesn't send it. */
    app_version?: string
    last_ip?: string
    first_seen_at: string
    last_seen_at: string
    access_count: number
    /** Present while the admin has the device blocked. */
    blocked_at?: string
  }[]
  account_labels: Record<string, string>
}

/** Dates as ISO strings: the list is rendered by a client component. */
export interface Device {
  id: string
  accountId: string
  name: string
  osUser?: string
  appVersion?: string
  lastIp?: string
  firstSeenAt: string
  lastSeenAt: string
  accessCount: number
  blockedAt?: string
}

export interface DeviceDirectory {
  devices: Device[]
  labels: AccountLabels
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
      accountId: device.account_id,
      name: device.name,
      osUser: device.os_user,
      appVersion: device.app_version,
      lastIp: device.last_ip,
      firstSeenAt: device.first_seen_at,
      lastSeenAt: device.last_seen_at,
      accessCount: device.access_count,
      blockedAt: device.blocked_at,
    })),
    labels: response.account_labels ?? {},
  }
}

/** `null` when the database doesn't answer. */
export async function readDevices(): Promise<DeviceDirectory | null> {
  try {
    return await listDevices()
  } catch (error) {
    console.error('failed to read devices', error)
    return null
  }
}
