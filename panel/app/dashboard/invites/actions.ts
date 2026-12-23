'use server'

import { revalidatePath } from 'next/cache'
import { resultMessage, type ActionResult } from '@/lib/action-result'
import { recordAudit } from '@/lib/audit'
import { deleteInvite as deleteInviteRecord } from '@/lib/invites'
import { reactivateInviteOnServer, revokeInviteOnServer } from '@/lib/provisiond'
import { requireAdmin } from '@/lib/require-admin'

export async function revokeInvite(inviteId: string): Promise<ActionResult> {
  const admin = await requireAdmin()
  if (!admin.ok) return { ok: false, error: 'Sem permissão.' }

  const result = await revokeInviteOnServer(inviteId)
  await recordAudit({
    actorId: admin.user.id,
    action: 'revokeInvite',
    target: inviteId,
    ok: result.ok,
    detail: resultMessage(result),
  })

  if (!result.ok) return { ok: false, error: result.error }

  revalidatePath('/dashboard', 'layout')

  return { ok: true, message: 'Chave revogada' }
}

export async function reactivateInvite(inviteId: string): Promise<ActionResult> {
  const admin = await requireAdmin()
  if (!admin.ok) return { ok: false, error: 'Sem permissão.' }

  const result = await reactivateInviteOnServer(inviteId)
  await recordAudit({
    actorId: admin.user.id,
    action: 'reactivateInvite',
    target: inviteId,
    ok: result.ok,
    detail: resultMessage(result),
  })

  if (!result.ok) return { ok: false, error: result.error }

  revalidatePath('/dashboard', 'layout')
  return { ok: true, message: 'Chave reativada' }
}

/** Revoked first: if deleting then fails, the key has already stopped working. */
export async function deleteInvite(inviteId: string): Promise<ActionResult> {
  const admin = await requireAdmin()
  if (!admin.ok) return { ok: false, error: 'Sem permissão.' }

  const revoked = await revokeInviteOnServer(inviteId)
  if (!revoked.ok) {
    await recordAudit({
      actorId: admin.user.id,
      action: 'deleteInvite',
      target: inviteId,
      ok: false,
      detail: resultMessage(revoked),
    })
    return { ok: false, error: revoked.error }
  }

  let deleted: boolean
  try {
    deleted = await deleteInviteRecord(inviteId)
  } catch (error) {
    console.error('failed to delete invite', error)
    return {
      ok: false,
      error: 'Revoguei, mas não consegui excluir. Tente de novo.',
    }
  }

  await recordAudit({
    actorId: admin.user.id,
    action: 'deleteInvite',
    target: inviteId,
    ok: deleted,
    detail: deleted ? resultMessage(revoked) : 'invite not found',
  })

  revalidatePath('/dashboard', 'layout')

  if (!deleted) return { ok: false, error: 'A chave já tinha sido excluída.' }
  return { ok: true, message: 'Chave excluída' }
}
