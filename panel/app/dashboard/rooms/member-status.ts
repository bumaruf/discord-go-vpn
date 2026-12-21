import type { Room } from '@/lib/rooms'

export type MemberStatus = 'online' | 'switched_off' | 'offline'

export const MEMBER_STATUS_LABEL: Record<MemberStatus, string> = {
  online: 'online',
  switched_off: 'desligado',
  offline: 'offline',
}

export function memberStatus(
  member: Pick<Room['members'][number], 'online' | 'switched_off'>,
): MemberStatus {
  if (member.online) return 'online'
  return member.switched_off ? 'switched_off' : 'offline'
}

export function countOnline(members: { status: MemberStatus }[]): number {
  return members.filter((m) => m.status === 'online').length
}
