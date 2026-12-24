'use server'

import { revalidatePath } from 'next/cache'
import { resultMessage, type ActionResult } from '@/lib/action-result'
import { recordAudit } from '@/lib/audit'
import { blockDeviceOnServer, unblockDeviceOnServer } from '@/lib/provisiond'
import { requireAdmin } from '@/lib/require-admin'

/** Lasts until `unblockDevice`: the device's leases drop and its next ones are refused. */
export async function blockDevice(deviceId: string): Promise<ActionResult> {
  return changeBlock(deviceId, true)
}

export async function unblockDevice(deviceId: string): Promise<ActionResult> {
  return changeBlock(deviceId, false)
}

async function changeBlock(deviceId: string, blocked: boolean): Promise<ActionResult> {
  const admin = await requireAdmin()
  if (!admin.ok) return { ok: false, error: 'Sem permissão.' }

  const result = await (blocked ? blockDeviceOnServer : unblockDeviceOnServer)(deviceId)
  await recordAudit({
    actorId: admin.user.id,
    action: blocked ? 'blockDevice' : 'unblockDevice',
    target: deviceId,
    ok: result.ok,
    detail: result.ok && blocked ? `disconnected ${result.affected}` : resultMessage(result),
  })

  revalidatePath('/dashboard', 'layout')
  return result
}
