import type { AuditEntry } from './audit'

/** Names for the ids an audit entry stores, by id. */
export interface AuditNames {
  accounts: Record<string, string>
  /** Already with their account: "gabi-pc, de Gabi". */
  devices: Record<string, string>
  invites: Record<string, string>
}

/** An audit entry in the words the panel shows. */
export interface AuditText {
  /** In the past, without who did it: "Suspendeu a conta". */
  action: string
  target: string
  /** What came of it, when the entry tells: "Caíram 2 conexões". */
  result: string | null
}

export function auditText(entry: AuditEntry, names: AuditNames): AuditText {
  void names
  return { action: entry.action, target: entry.target, result: null }
}
