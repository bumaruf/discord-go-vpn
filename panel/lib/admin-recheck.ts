import 'server-only'

import { listAccounts } from './accounts'
import { PASSWORD_ADMIN_ID } from './admin'
import type { Role } from './types'

/** How long a panel session trusts the admin role it signed in with. */
export const ADMIN_RECHECK_MS = 5 * 60 * 1000

export interface AdminToken {
  uid?: string
  role?: Role
  checkedAt?: number
}

/**
 * Asks provisiond again, every ADMIN_RECHECK_MS, whether the signed-in account is still an active
 * admin, so a suspension or a demotion ends its panel session within minutes instead of at the
 * session's expiry. null ends the session; a server that doesn't answer keeps it.
 */
export async function recheckAdmin<T extends object>(token: T, now: number): Promise<T | null> {
  // A cast, like auth.config.ts's TokenClaims: the JWT type declares none of the panel's claims.
  const { uid, checkedAt } = token as AdminToken
  if (!uid || uid === PASSWORD_ADMIN_ID) return token
  if (checkedAt !== undefined && now - checkedAt < ADMIN_RECHECK_MS) return token

  let accounts
  try {
    accounts = await listAccounts()
  } catch {
    return token
  }
  const account = accounts.find((a) => a.id === uid)
  if (!account || account.suspended || account.role !== 'admin') return null
  return { ...token, checkedAt: now }
}
