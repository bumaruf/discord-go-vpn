import type { Invite } from '@/lib/invites'
import { fullDate } from './dates'

export type AccessKeyState = 'active' | 'revoked' | 'expired' | 'full'

export const ACCESS_KEY_STATE_LABEL: Record<AccessKeyState, string> = {
  active: 'Ativa',
  revoked: 'Revogada',
  expired: 'Vencida',
  full: 'Sem vagas',
}

export interface AccessKeyRow {
  id: string
  label: string
  code: string
  signups: number
  maxSignups: number | null
  created: string
  expires: string
  state: AccessKeyState
}

export function accessKeyState(invite: Invite, now: number): AccessKeyState {
  if (!invite.active) return 'revoked'
  if (invite.expiresAt && invite.expiresAt.getTime() <= now) return 'expired'
  if (invite.maxSignups !== null && invite.signupCount >= invite.maxSignups) return 'full'
  return 'active'
}

export function accessKeyRow(invite: Invite, now: number): AccessKeyRow {
  return {
    id: invite.id,
    label: invite.label,
    code: invite.code,
    signups: invite.signupCount,
    maxSignups: invite.maxSignups,
    created: fullDate.format(invite.createdAt),
    expires: invite.expiresAt ? fullDate.format(invite.expiresAt) : 'Sem validade',
    state: accessKeyState(invite, now),
  }
}

/** The accounts a key created, against its limit when it has one. */
export function peopleText({
  signups,
  maxSignups,
}: Pick<AccessKeyRow, 'signups' | 'maxSignups'>): string {
  return maxSignups === null ? String(signups) : `${signups} de ${maxSignups}`
}
