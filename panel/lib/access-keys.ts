import 'server-only'

import type { Invite, InviteKind } from './invites'
import { actOnProvisiond } from './provisiond'

/** POST /admin/access-keys (testdata/contracts/admin-access-key-request.json). */
export interface CreateAccessKeyRequest {
  label: string
  kind: string
  max_signups?: number
  expires_at?: string
  created_by: string
}

export interface NewAccessKey {
  label: string
  kind: InviteKind
  maxSignups: number | null
  expiresAt: Date | null
  createdBy: string
}

/** provisiond draws the key; an individual one takes one person whatever maxSignups says. */
export function createAccessKey(key: NewAccessKey) {
  const body: CreateAccessKeyRequest = {
    label: key.label,
    kind: key.kind,
    created_by: key.createdBy,
    ...(key.maxSignups === null ? {} : { max_signups: key.maxSignups }),
    ...(key.expiresAt === null ? {} : { expires_at: key.expiresAt.toISOString() }),
  }
  return actOnProvisiond<{ key: string }>('POST', '/admin/access-keys', body)
}

/** internal/accesskey's Prefix. The codes of the signup links from before it no longer work. */
const PREFIX = 'SHADE-'

export function accessKeys(invites: Invite[]): (Invite & { code: string })[] {
  return invites.filter((invite) => invite.code?.startsWith(PREFIX)) as (Invite & {
    code: string
  })[]
}
