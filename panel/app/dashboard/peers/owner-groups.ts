import type { OwnerLabels } from '@/lib/devices'
import type { ListedDevice } from './listed-devices'

export type { OwnerLabels }

export interface DeviceGroup {
  id: string
  label: string
  devices: ListedDevice[]
}

const ACCOUNT_KEY = 'account:'

export type Owned = Pick<ListedDevice, 'inviteId' | 'accountId'>

/** A device belongs to its account; a device from before accounts, to its legacy invite. */
export function ownerKey(device: Owned): string {
  if (device.accountId) return `${ACCOUNT_KEY}${device.accountId}`
  return device.inviteId ?? ''
}

export function isAccountKey(key: string): boolean {
  return key.startsWith(ACCOUNT_KEY)
}

/** A filter chip for an owner, saying whether it is an account or a v1 invite. */
export function ownerChip(key: string, label: string): string {
  if (isAccountKey(key)) return `Conta: ${label}`
  return key ? `Token: ${label}` : label
}

/**
 * A missing label is an account or invite deleted from the database whose devices remain. Without
 * the database, `labels` is `null` and nothing tells whether the owner still exists.
 */
export function ownerLabel(device: Owned, labels: OwnerLabels | null): string {
  if (device.accountId) {
    return labels ? (labels.accounts[device.accountId] ?? 'Conta removida') : 'Conta desconhecida'
  }
  if (!device.inviteId) return 'Sem conta'
  return labels ? (labels.invites[device.inviteId] ?? 'Token removido') : 'Token desconhecido'
}

export function groupByOwner(devices: ListedDevice[], labels: OwnerLabels | null): DeviceGroup[] {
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

  // Largest group first, and devices without an owner always last.
  return [...groups.values()].sort((a, b) => {
    if (a.id === '') return 1
    if (b.id === '') return -1
    return b.devices.length - a.devices.length
  })
}
