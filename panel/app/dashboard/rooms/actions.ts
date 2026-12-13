'use server'

import { revalidatePath } from 'next/cache'
import { resultMessage, type ActionResult } from '@/lib/action-result'
import { recordAudit } from '@/lib/audit'
import { requireAdmin } from '@/lib/require-admin'
import { deleteRoom as deleteRoomOnServer } from '@/lib/rooms'

/** Members' apps drop the room's network at their next renewal, within a minute. */
export async function deleteRoom(roomId: string, name: string): Promise<ActionResult> {
  const admin = await requireAdmin()
  if (!admin.ok) return { ok: false, error: 'Sem permissão.' }

  const result = await deleteRoomOnServer(roomId)
  await recordAudit({
    actorId: admin.user.id,
    action: 'deleteRoom',
    target: name,
    ok: result.ok,
    detail: resultMessage(result),
  })
  if (!result.ok) return result

  revalidatePath('/dashboard/rooms')
  return { ok: true, message: `Sala ${name} apagada` }
}
