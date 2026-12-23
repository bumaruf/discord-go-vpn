import type { AccountLabels } from '@/lib/devices'
import type { ListedDevice } from './listed-devices'

export interface DeviceGroup {
  id: string
  label: string
  devices: ListedDevice[]
}

const ACCOUNT_KEY = 'account:'

type Owned = Pick<ListedDevice, 'accountId'>

export function ownerKey(device: Owned): string {
  return `${ACCOUNT_KEY}${device.accountId}`
}

export function isAccountKey(key: string): boolean {
  return key.startsWith(ACCOUNT_KEY)
}

export function ownerChip(key: string, label: string): string {
  return key ? `Conta: ${label}` : label
}

/**
 * A missing label is an account deleted from the database whose devices remain. Without the
 * database, `labels` is `null` and nothing tells whether the account still exists.
 */
export function ownerLabel(device: Owned, labels: AccountLabels | null): string {
  return labels ? (labels[device.accountId] ?? 'Conta removida') : 'Conta desconhecida'
}

export function groupByOwner(devices: ListedDevice[], labels: AccountLabels | null): DeviceGroup[] {
  const groups = new Map<string, DeviceGroup>()

  for (const device of devices) {
    const id = ownerKey(device)
    let group = groups.get(id)

    if (!group) {
      group = { id, label: ownerLabel(device, labels), devices: [] }
      groups.set(id, group)
    }
    group.devices.push(device)
  }

  return [...groups.values()].sort((a, b) => b.devices.length - a.devices.length)
}
