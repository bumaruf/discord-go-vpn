import { redirect } from 'next/navigation'
import type { NextResponse } from 'next/server'
import { cache } from 'react'
import { errorResponse } from './api-response'
import type { Session } from 'next-auth'
import { auth } from '@/auth'

export type DeniedStatus = 401 | 403

export type AdminCheck = { ok: true; user: Session['user'] } | { ok: false; status: DeniedStatus }

/** Once per request, since the check may ask provisiond (lib/admin-recheck.ts). */
export const requireAdmin = cache(async (): Promise<AdminCheck> => {
  const session = await auth()
  if (!session?.user) return { ok: false, status: 401 }
  if (session.user.role !== 'admin') return { ok: false, status: 403 }
  return { ok: true, user: session.user }
})

/**
 * For every page under /dashboard: moving between them doesn't render the layout again, and the
 * proxy trusts the role the session started with.
 */
export async function requireAdminPage(): Promise<Session['user']> {
  const admin = await requireAdmin()
  if (!admin.ok) redirect('/login')
  return admin.user
}

const DENIED_ERROR: Record<DeniedStatus, string> = {
  401: 'não autenticado',
  403: 'sem permissão',
}

export function deniedResponse(status: DeniedStatus): NextResponse {
  return errorResponse(DENIED_ERROR[status], status)
}
