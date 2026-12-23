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
    prefix: string
    status: string
    created_at: string
    max_leases: number | null
    device_count: number
    /** The access key; v1 invites have only their token's prefix. */
    code?: string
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
  code: string | null
  maxSignups: number | null
  signupCount: number
  expiresAt: Date | null
}

export function isInviteKind(value: unknown): value is InviteKind {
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
    code: invite.code ?? null,
    maxSignups: invite.max_signups,
    signupCount: invite.signup_count,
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
