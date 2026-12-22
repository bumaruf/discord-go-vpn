import type { LivePeer } from '@/lib/live-snapshot'
import { devicesInScope } from '../peers/device-scope'
import { countOnline, type ListedDevice } from '../peers/listed-devices'

/** Every lease through the invite, an adopted device's too: what revoking it drops. */
export function countOnlineByInvite(peers: LivePeer[]): Map<string, number> {
  const onlineByInvite = new Map<string, number>()
  for (const p of peers) {
    if (!p.online || !p.invite_id) continue
    onlineByInvite.set(p.invite_id, (onlineByInvite.get(p.invite_id) ?? 0) + 1)
  }
  return onlineByInvite
}

/** The invite's v1 devices, as the v1 list shows them: without the ones accounts adopted. */
export function countV1Devices(
  devices: ListedDevice[],
  inviteId: string,
): { total: number; online: number } {
  const own = devicesInScope(devices, 'invites').filter((device) => device.inviteId === inviteId)
  return { total: own.length, online: countOnline(own) }
}
