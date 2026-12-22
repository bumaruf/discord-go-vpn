import type { Device } from '@/lib/devices'
import type { LiveSnapshot } from '@/lib/live-snapshot'
import { isInactive } from '../peers/device-filters'
import { devicesInScope } from '../peers/device-scope'
import { countOnline, listedDevices } from '../peers/listed-devices'

/** What the database knows of who is or was here; `null` where it didn't answer. */
export interface Registry {
  devices: Device[] | null
  /** v1 tokens, active or revoked. */
  invites: number | null
}

export interface V1Usage {
  /** False only when it is certain that no token and no v1 device is left. */
  exists: boolean
  online: number
  /** Devices on the tunnel or seen lately, the ones the list shows by default. */
  inUse: number
}

export function v1Usage(registry: Registry, snapshot: LiveSnapshot): V1Usage {
  // The stream's clock, like the device list's.
  const now = Date.parse(snapshot.generated_at) || undefined
  const devices = devicesInScope(listedDevices(registry.devices ?? [], snapshot.peers), 'invites')
  return {
    exists: registry.invites !== 0 || registry.devices === null || devices.length > 0,
    online: countOnline(devices),
    inUse: devices.filter((device) => !isInactive(device, now)).length,
  }
}
