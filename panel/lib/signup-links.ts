import 'server-only'

import type { InviteKind } from './invites'
import { actOnProvisiond } from './provisiond'

/** POST /admin/signup-links (testdata/contracts/admin-signup-link-request.json). */
export interface CreateSignupLinkRequest {
  label: string
  kind: string
  max_signups?: number
  expires_at?: string
  created_by: string
}

export interface NewSignupLink {
  label: string
  kind: InviteKind
  maxSignups: number | null
  expiresAt: Date | null
  createdBy: string
}

/** provisiond draws the code; an individual link takes one signup whatever maxSignups says. */
export function createSignupLink(link: NewSignupLink) {
  const body: CreateSignupLinkRequest = {
    label: link.label,
    kind: link.kind,
    created_by: link.createdBy,
    ...(link.maxSignups === null ? {} : { max_signups: link.maxSignups }),
    ...(link.expiresAt === null ? {} : { expires_at: link.expiresAt.toISOString() }),
  }
  return actOnProvisiond<{ code: string }>('POST', '/admin/signup-links', body)
}

/** The page people open to sign up: /i/<code> on the panel. */
export function signupLinkUrl(origin: string, code: string): string {
  return `${origin.replace(/\/$/, '')}/i/${code}`
}
