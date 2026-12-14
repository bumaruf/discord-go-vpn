import type { OwnerLabels } from '@/lib/devices'
import type { ListedDevice } from './listed-devices'

export type { OwnerLabels }

export const NO_LABELS: OwnerLabels = { invites: {}, accounts: {} }

export interface DeviceGroup {
  id: string
  label: string
  devices: ListedDevice[]
}

type Owned = Pick<ListedDevice, 'inviteId' | 'accountId'>

/** A device belongs to its account; a device from before accounts, to its legacy invite. */
export function ownerKey(device: Owned): string {
  if (device.accountId) return `account:${device.accountId}`
  return device.inviteId ?? ''
}

/** A filter chip for an owner, saying whether it is an account or a v1 invite. */
export function ownerChip(key: string, label: string): string {
  if (key.startsWith('account:')) return `Conta: ${label}`
  return key ? `Convite: ${label}` : label
}

/** A missing label is an account or invite deleted from the database whose devices remain. */
export function ownerLabel(device: Owned, labels: OwnerLabels): string {
  if (device.accountId) return labels.accounts[device.accountId] ?? 'Conta removida'
  if (!device.inviteId) return 'Sem convite'
  return labels.invites[device.inviteId] ?? 'Convite removido'
}

export function groupByOwner(devices: ListedDevice[], labels: OwnerLabels): DeviceGroup[] {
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
