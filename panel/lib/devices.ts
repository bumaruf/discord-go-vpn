import 'server-only'

import { readProvisiond } from './provisiond'

/** GET /admin/devices (testdata/contracts/panel-devices.json). */
export interface DevicesResponse {
  devices: {
    id: string
    account_id: string
    name: string
    os_user?: string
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

/**
 * Every registered device, the most recently seen first — including the ones not connected now,
 * which hold the usage history of their leases.
 */
export async function listDevices(): Promise<{ devices: Device[] }> {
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
  }
}

/** `null` when the database doesn't answer. */
export async function readDevices(): Promise<Device[] | null> {
  try {
    return (await listDevices()).devices
  } catch (error) {
    console.error('failed to read devices', error)
    return null
  }
}
