'use server'

import { revalidatePath } from 'next/cache'
import { resultMessage, type ActionResult } from '@/lib/action-result'
import { recordAudit } from '@/lib/audit'
import { requireAdmin } from '@/lib/require-admin'
import { saveSettings as saveOnServer } from '@/lib/settings'
import { parseDraft, type SettingsDraft } from './settings-draft'

export async function saveSettings(draft: SettingsDraft): Promise<ActionResult> {
  const admin = await requireAdmin()
  if (!admin.ok) return { ok: false, error: 'Sem permissão.' }

  const settings = parseDraft(draft)
  if (!settings) {
    return { ok: false, error: 'Confira os números: algum ficou fora do limite.' }
  }

  const result = await saveOnServer(settings)
  await recordAudit({
    actorId: admin.user.id,
    action: 'saveSettings',
    target: 'settings',
    ok: result.ok,
    detail: result.ok ? JSON.stringify(settings) : resultMessage(result),
  })
  if (!result.ok) return result

  revalidatePath('/dashboard/settings')
  return { ok: true, message: 'Configurações salvas. Já estão valendo.' }
}
