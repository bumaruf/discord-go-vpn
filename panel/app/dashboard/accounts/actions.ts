'use server'

import { revalidatePath } from 'next/cache'
import {
  setAccountRole as setRoleOnServer,
  setAccountSuspended,
  type AccountRole,
} from '@/lib/accounts'
import { resultMessage, type ActionResult } from '@/lib/action-result'
import { recordAudit } from '@/lib/audit'
import { requireAdmin } from '@/lib/require-admin'

export async function suspendAccount(accountId: string, suspended: boolean): Promise<ActionResult> {
  const admin = await requireAdmin()
  if (!admin.ok) return { ok: false, error: 'Sem permissão.' }
  if (suspended && accountId === admin.user.id) {
    return { ok: false, error: 'Você não pode suspender a própria conta.' }
  }

  const result = await setAccountSuspended(accountId, suspended)
  await recordAudit({
    actorId: admin.user.id,
    action: suspended ? 'suspendAccount' : 'reactivateAccount',
    target: accountId,
    ok: result.ok,
    detail: result.ok && suspended ? `disconnected ${result.affected}` : resultMessage(result),
  })

  // A failure too: the account's history shows it.
  revalidatePath('/dashboard', 'layout')
  return result.ok ? { ok: true, message: result.message } : result
}

export async function setAccountRole(accountId: string, role: AccountRole): Promise<ActionResult> {
  const admin = await requireAdmin()
  if (!admin.ok) return { ok: false, error: 'Sem permissão.' }
  if (role !== 'admin' && accountId === admin.user.id) {
    return { ok: false, error: 'Você não pode tirar o seu próprio papel de administrador.' }
  }

  const result = await setRoleOnServer(accountId, role)
  await recordAudit({
    actorId: admin.user.id,
    action: 'setAccountRole',
    target: accountId,
    ok: result.ok,
    detail: result.ok ? role : result.error,
  })

  revalidatePath('/dashboard', 'layout')
  return result.ok ? { ok: true, message: result.message } : result
}
