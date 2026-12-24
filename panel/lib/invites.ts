import 'server-only'

import { INVITE_KIND, INVITE_STATUS, type ValueOf } from './mongo-names'
import { readProvisiond, writeProvisiond } from './provisiond'

export type InviteKind = ValueOf<typeof INVITE_KIND>

/** GET /admin/invites (testdata/contracts/panel-invites.json). */
export interface InvitesResponse {
  invites: {
    id: string
    label: string
    kind: string
    status: string
    created_at: string
    /** The access key. */
    code: string
    max_signups: number | null
    signup_count: number
    expires_at: string | null
  }[]
}

export interface Invite {
  id: string
  label: string
  kind: InviteKind
  active: boolean
  code: string
  maxSignups: number | null
  signupCount: number
  createdAt: Date
  expiresAt: Date | null
}

function isInviteKind(value: unknown): value is InviteKind {
  return Object.values(INVITE_KIND).includes(value as InviteKind)
}

/** Newest first. */
export async function listRecentInvites(): Promise<Invite[]> {
  const { invites } = await readProvisiond<InvitesResponse>('/admin/invites')
  return invites.map((invite) => ({
    id: invite.id,
    label: invite.label,
    kind: isInviteKind(invite.kind) ? invite.kind : INVITE_KIND.individual,
    active: invite.status === INVITE_STATUS.active,
    code: invite.code,
    maxSignups: invite.max_signups,
    signupCount: invite.signup_count,
    createdAt: new Date(invite.created_at),
    expiresAt: invite.expires_at ? new Date(invite.expires_at) : null,
  }))
}

/** `null` when the database doesn't answer. */
export async function readInvites(): Promise<Invite[] | null> {
  try {
    return await listRecentInvites()
  } catch (error) {
    console.error('failed to list invites', error)
    return null
  }
}

/** False when nothing matched. */
export function deleteInvite(inviteId: string): Promise<boolean> {
  return writeProvisiond('DELETE', `/admin/invites/${encodeURIComponent(inviteId)}`)
}
