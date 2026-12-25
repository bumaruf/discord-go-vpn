import type { ListedDevice } from './listed-devices'

export const UNNAMED_DEVICE = 'sem nome'

/** The hostname the client sent, followed by the OS user when there is one. */
export function deviceName(device: Pick<ListedDevice, 'name' | 'osUser'>): string {
  const name = device.name || UNNAMED_DEVICE
  return device.osUser ? `${name} · ${device.osUser}` : name
}
