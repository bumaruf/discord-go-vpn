'use server'

import { revalidatePath } from 'next/cache'
import { resultMessage, type ActionResult } from '@/lib/action-result'
import { recordAudit, type AuditAction } from '@/lib/audit'
import { blockDeviceOnServer, unblockDeviceOnServer } from '@/lib/provisiond'
import { requireAdmin } from '@/lib/require-admin'

/** Lasts until `unblockDevice`: the device's leases drop and its next ones are refused. */
export async function blockDevice(deviceId: string): Promise<ActionResult> {
  return changeBlock('blockDevice', deviceId, blockDeviceOnServer)
}

export async function unblockDevice(deviceId: string): Promise<ActionResult> {
  return changeBlock('unblockDevice', deviceId, unblockDeviceOnServer)
}

async function changeBlock(
  action: AuditAction,
  deviceId: string,
  change: (deviceId: string) => Promise<ActionResult>,
): Promise<ActionResult> {
  const admin = await requireAdmin()
  if (!admin.ok) return { ok: false, error: 'Sem permissão.' }

  const result = await change(deviceId)

  await recordAudit({
    actorId: admin.user.id,
    action,
    target: deviceId,
    ok: result.ok,
    detail: resultMessage(result),
  })

  revalidatePath('/dashboard', 'layout')
  return result
}
