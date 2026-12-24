import 'server-only'

import { AUDIT_ACTION } from './mongo-names'
import { readProvisiond, writeProvisiond } from './provisiond'

/** POST /admin/audit (testdata/contracts/panel-audit.json). */
export interface AuditRequest {
  actor_id: string
  action: string
  target: string
  ok: boolean
  detail: string
}

/** GET /admin/audit (testdata/contracts/panel-audit-entries.json). */
export interface AuditEntriesResponse {
  entries: {
    id: string
    at: string
    actor_id: string
    action: string
    target: string
    ok: boolean
    detail: string
  }[]
}

export type AuditAction = keyof typeof AUDIT_ACTION

export interface AuditEntry {
  actorId: string
  action: AuditAction
  target: string
  ok: boolean
  detail: string
}

export interface AuditLogEntry extends AuditEntry {
  id: string
  at: Date
}

export interface AuditQuery {
  /** Up to 200; 100 when absent. */
  limit?: number
  /** The id of the previous page's last entry. */
  before?: string
  /** Any of these; every action when absent or empty. */
  actions?: AuditAction[]
  /** Any of these; every target when absent or empty. */
  targets?: string[]
}

/** Never throws: a lost audit row must not undo the action or hide its result from the admin. */
export async function recordAudit({ actorId, action, target, ok, detail }: AuditEntry) {
  const body: AuditRequest = { actor_id: actorId, action: AUDIT_ACTION[action], target, ok, detail }
  try {
    await writeProvisiond('POST', '/admin/audit', body)
  } catch (error) {
    console.error('failed to record the audit entry', error)
  }
}

function auditActionOf(stored: string): AuditAction | undefined {
  const actions = Object.keys(AUDIT_ACTION) as AuditAction[]
  return actions.find((action) => AUDIT_ACTION[action] === stored)
}

/** Newest first; `null` when the database doesn't answer. */
export async function readAudit({
  limit,
  before,
  actions = [],
  targets = [],
}: AuditQuery = {}): Promise<AuditLogEntry[] | null> {
  const query = new URLSearchParams()
  if (limit !== undefined) query.set('limit', String(limit))
  if (before !== undefined) query.set('before', before)
  for (const action of actions) query.append('action', AUDIT_ACTION[action])
  for (const target of targets) query.append('target', target)

  try {
    const { entries } = await readProvisiond<AuditEntriesResponse>(
      query.size > 0 ? `/admin/audit?${query}` : '/admin/audit',
    )
    return entries.flatMap(({ id, at, actor_id, action: stored, target, ok, detail }) => {
      // A server deployed before the panel may know a newer action.
      const action = auditActionOf(stored)
      return action ? [{ id, at: new Date(at), actorId: actor_id, action, target, ok, detail }] : []
    })
  } catch (error) {
    console.error('failed to read the audit log', error)
    return null
  }
}
