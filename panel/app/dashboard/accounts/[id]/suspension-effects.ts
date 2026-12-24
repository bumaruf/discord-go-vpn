import { UNNAMED_DEVICE } from '@/lib/device-name'
import type { AccountView } from '@/lib/account-view'
import { joinNames } from '../join-names'

export interface SuspensionEffect {
  kind: 'tunnel' | 'room' | 'session'
  text: string
}

/** What suspending the account takes down now. */
export function suspensionEffects(
  account: Pick<AccountView, 'devices' | 'rooms' | 'roomsOnline'>,
): SuspensionEffect[] {
  const effects: SuspensionEffect[] = []

  // Every lease, not only the ones on the tunnel now: the server drops the silent ones too.
  const tunnels = account.devices.filter((device) => device.peer)
  if (tunnels.length > 0) {
    const count = tunnels.length === 1 ? 'Cai 1 túnel' : `Caem ${tunnels.length} túneis`
    const devices = joinNames(tunnels.map((device) => device.name || UNNAMED_DEVICE))
    effects.push({ kind: 'tunnel', text: `${count} do Discord, em ${devices}` })
  }

  const rooms = account.rooms.filter(({ member }) => member.online).map(({ room }) => room.name)
  if (rooms.length > 0 || account.roomsOnline) {
    const which = rooms.length === 1 ? 'a sala' : 'as salas'
    const text = `Cai a conexão com ${which} ${joinNames(rooms)}`.trimEnd()
    effects.push({ kind: 'room', text })
  }

  effects.push({ kind: 'session', text: 'Sai do app em todos os dispositivos' })
  return effects
}
