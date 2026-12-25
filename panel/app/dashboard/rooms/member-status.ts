import type { StatusTone } from '@/components/ui/status-dot'
import type { Room } from '@/lib/rooms'

export type MemberStatus = 'online' | 'switched_off' | 'offline'

export const MEMBER_STATUS_LABEL: Record<MemberStatus, string> = {
  online: 'online',
  switched_off: 'desligado',
  offline: 'offline',
}

export const MEMBER_STATUS_TONE: Record<MemberStatus, StatusTone> = {
  online: 'online',
  switched_off: 'switchedOff',
  offline: 'offline',
}

export function memberStatus(
  member: Pick<Room['members'][number], 'online' | 'switched_off'>,
): MemberStatus {
  if (member.online) return 'online'
  return member.switched_off ? 'switched_off' : 'offline'
}
