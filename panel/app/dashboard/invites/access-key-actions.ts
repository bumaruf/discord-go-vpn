'use server'

import type { ActionResult } from '@/lib/action-result'
import { recordAudit } from '@/lib/audit'
import { isInviteKind } from '@/lib/invites'
import { requireAdmin } from '@/lib/require-admin'
import { createAccessKey as createOnServer } from '@/lib/access-keys'

const MAX_SIGNUPS_LIMIT = 1000
const VALIDITY_DAYS = [1, 7, 30] as const

export async function createAccessKey(formData: FormData): Promise<ActionResult<{ key: string }>> {
  const admin = await requireAdmin()
  if (!admin.ok) return { ok: false, error: 'Sem permissão.' }

  const label = String(formData.get('label') ?? '').trim()
  if (!label || label.length > 60) {
    return { ok: false, error: 'Dê um nome à chave, de até 60 caracteres.' }
  }
  const kind = formData.get('kind')
  if (!isInviteKind(kind))
    return { ok: false, error: 'Escolha se a chave é individual ou de grupo.' }

  const rawMax = String(formData.get('maxSignups') ?? '').trim()
  const maxSignups = rawMax === '' ? null : Number(rawMax)
  if (
    maxSignups !== null &&
    !(Number.isInteger(maxSignups) && maxSignups >= 1 && maxSignups <= MAX_SIGNUPS_LIMIT)
  ) {
    return {
      ok: false,
      error: `O número de pessoas vai de 1 a ${MAX_SIGNUPS_LIMIT}, ou fica vazio.`,
    }
  }
  const days = Number(formData.get('validity'))
  const expiresAt = (VALIDITY_DAYS as readonly number[]).includes(days)
    ? new Date(Date.now() + days * 24 * 60 * 60 * 1000)
    : null

  const result = await createOnServer({
    label,
    kind,
    maxSignups,
    expiresAt,
    createdBy: admin.user.id,
  })
  await recordAudit({
    actorId: admin.user.id,
    action: 'createAccessKey',
    target: label,
    ok: result.ok,
    detail: result.ok
      ? `${kind} max ${maxSignups ?? 'none'} expires ${expiresAt?.toISOString() ?? 'never'}`
      : result.error,
  })
  if (!result.ok) return result

  // Refreshed when the dialog closes: refreshing here can unmount it, with the key on screen.
  return {
    ok: true,
    message: 'Chave de acesso criada',
    key: result.response.key,
  }
}
