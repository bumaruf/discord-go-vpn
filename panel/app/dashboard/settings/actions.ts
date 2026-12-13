'use server'

import { revalidatePath } from 'next/cache'
import { resultMessage, type ActionResult } from '@/lib/action-result'
import { recordAudit } from '@/lib/audit'
import { requireAdmin } from '@/lib/require-admin'
import { saveSettings as saveOnServer, SETTINGS_LIMITS, type ServerSettings } from '@/lib/settings'

function whole(raw: FormDataEntryValue | null, { min, max }: { min: number; max: number }) {
  const n = Number(raw)
  return Number.isInteger(n) && n >= min && n <= max ? n : null
}

export async function saveSettings(formData: FormData): Promise<ActionResult> {
  const admin = await requireAdmin()
  if (!admin.ok) return { ok: false, error: 'Sem permissão.' }

  const roomsPerAccount = whole(formData.get('roomsPerAccount'), SETTINGS_LIMITS.roomsPerAccount)
  const defaultMaxMembers = whole(
    formData.get('defaultMaxMembers'),
    SETTINGS_LIMITS.defaultMaxMembers,
  )
  const accountMaxLeases = whole(formData.get('accountMaxLeases'), SETTINGS_LIMITS.accountMaxLeases)
  if (roomsPerAccount === null || defaultMaxMembers === null || accountMaxLeases === null) {
    return { ok: false, error: 'Confira os números: algum ficou fora do limite.' }
  }
  const settings: ServerSettings = {
    room_creation: formData.get('roomCreation') === 'admins' ? 'admins' : 'everyone',
    rooms_per_account: roomsPerAccount,
    default_max_members: defaultMaxMembers,
    account_max_leases: accountMaxLeases,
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
  return { ok: true, message: 'Configurações salvas. Valem em até 30 segundos.' }
}
