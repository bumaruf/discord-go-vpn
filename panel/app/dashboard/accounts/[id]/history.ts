import type { AuditAction, AuditLogEntry } from '@/lib/audit'
import { auditNames, auditText } from '@/lib/audit-text'
import type { Device } from '@/lib/devices'
import type { Invite } from '@/lib/invites'

/** Something an admin did to the account or to one of its devices. */
export interface HistoryEvent {
  id: string
  /** ISO. */
  at: string
  action: AuditAction
  target: string
  ok: boolean
  text: string
  /** `null` when that account no longer exists. */
  actor: string | null
  result: string | null
}

export function accountHistory(
  entries: AuditLogEntry[],
  {
    devices,
    actors,
    selfId,
  }: {
    devices: Pick<Device, 'id' | 'accountId' | 'name'>[]
    /** Names by account id. */
    actors: Record<string, string>
    selfId: string | undefined
  },
): HistoryEvent[] {
  // Without the accounts, a device's name doesn't repeat whose it is.
  const names = auditNames([], devices, [])
  const deviceIds = new Set(devices.map((device) => device.id))

  return entries.map((entry) => {
    const { action, target, result } = auditText(entry, names)
    return {
      id: entry.id,
      at: entry.at.toISOString(),
      action: entry.action,
      target: entry.target,
      ok: entry.ok,
      text: deviceIds.has(entry.target) ? `${action} ${target}` : action,
      actor: entry.actorId === selfId ? 'Você' : (actors[entry.actorId] ?? null),
      result,
    }
  })
}

/** The access key an account came from. */
export type AccountKey =
  | { status: 'known'; id: string; label: string }
  /** The emails in ADMIN_EMAILS sign up without one. */
  | { status: 'none' }
  /** Deleted, or a v1 token, which the panel doesn't list. */
  | { status: 'missing' }
  /** The database didn't answer about the keys. */
  | { status: 'unknown' }

export function accountKey(inviteId: string | null, invites: Invite[] | null): AccountKey {
  if (!inviteId) return { status: 'none' }
  if (!invites) return { status: 'unknown' }
  const invite = invites.find((candidate) => candidate.id === inviteId)
  return invite ? { status: 'known', id: invite.id, label: invite.label } : { status: 'missing' }
}

export function creationText(key: AccountKey): string {
  switch (key.status) {
    case 'known':
      return `Conta criada com a chave ${key.label}`
    case 'none':
      return 'Conta criada sem chave de acesso'
    case 'missing':
      return 'Conta criada com uma chave que não está mais em Convites'
    case 'unknown':
      return 'Conta criada com uma chave de acesso'
  }
}
