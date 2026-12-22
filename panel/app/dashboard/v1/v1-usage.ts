import type { Device } from '@/lib/devices'
import type { LivePeer } from '@/lib/live-snapshot'
import { isInactive } from '../peers/device-filters'
import { devicesInScope } from '../peers/device-scope'
import { countOnline, listedDevices } from '../peers/listed-devices'

/** What the database knows of who is or was here; `null` where it didn't answer. */
export interface Registry {
  devices: Device[] | null
  /** v1 tokens, active or revoked. */
  tokens: number | null
}

export interface V1Usage {
  /** False only when it is certain that no token and no v1 device is left. */
  exists: boolean
  online: number
  /** Devices on the tunnel or seen lately, the ones the list shows by default. */
  inUse: number
}

export function v1Usage(registry: Registry, peers: LivePeer[], now?: number): V1Usage {
  const devices = devicesInScope(listedDevices(registry.devices ?? [], peers), 'tokens')
  return {
    exists: registry.tokens !== 0 || registry.devices === null || devices.length > 0,
    online: countOnline(devices),
    inUse: devices.filter((device) => !isInactive(device, now)).length,
  }
}
