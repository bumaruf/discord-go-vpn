'use server'

import { revalidatePath } from 'next/cache'
import { createAccessKey as createOnServer } from '@/lib/access-keys'
import type { ActionResult } from '@/lib/action-result'
import { recordAudit } from '@/lib/audit'
import { INVITE_KIND } from '@/lib/mongo-names'
import { requireAdmin } from '@/lib/require-admin'
import {
  expiryAfter,
  isValidPeople,
  MAX_LABEL_LENGTH,
  MAX_PEOPLE,
  UNLIMITED_PEOPLE,
  VALIDITY_DAYS,
} from './new-key'

export async function createAccessKey(formData: FormData): Promise<ActionResult<{ key: string }>> {
  const admin = await requireAdmin()
  if (!admin.ok) return { ok: false, error: 'Sem permissão.' }

  const label = String(formData.get('label') ?? '').trim()
  if (!label || label.length > MAX_LABEL_LENGTH) {
    return { ok: false, error: `Dê um nome à chave, de até ${MAX_LABEL_LENGTH} caracteres.` }
  }

  const people = String(formData.get('people') ?? '')
  const maxSignups = people === UNLIMITED_PEOPLE ? null : Number(people)
  if (!isValidPeople(maxSignups)) {
    return { ok: false, error: `O número de pessoas vai de 1 a ${MAX_PEOPLE}.` }
  }

  const days = VALIDITY_DAYS.find((option) => String(option) === formData.get('validity'))
  if (days === undefined) return { ok: false, error: 'Escolha a validade da chave.' }
  const expiresAt = expiryAfter(days, Date.now())

  const kind = maxSignups === 1 ? INVITE_KIND.individual : INVITE_KIND.global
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

  revalidatePath('/dashboard', 'layout')
  return { ok: true, message: 'Chave de acesso criada', key: result.response.key }
}
