import type { AuditAction, AuditLogEntry } from '@/lib/audit'
import { formatDayTitle, formatTime } from '@/lib/dates'
import { ROUTES } from '../routes'

export const KIND_PARAM = 'kind'
export const BEFORE_PARAM = 'before'

export const AUDIT_KINDS = ['all', 'accounts', 'devices', 'invites', 'rooms', 'settings'] as const

export type AuditKind = (typeof AUDIT_KINDS)[number]

const KIND_OF_ACTION: Record<AuditAction, Exclude<AuditKind, 'all'>> = {
  suspendAccount: 'accounts',
  reactivateAccount: 'accounts',
  setAccountRole: 'accounts',
  blockDevice: 'devices',
  unblockDevice: 'devices',
  createAccessKey: 'invites',
  revokeInvite: 'invites',
  reactivateInvite: 'invites',
  deleteInvite: 'invites',
  deleteRoom: 'rooms',
  saveSettings: 'settings',
}

/**
 * `all` names every action this panel knows: `readAudit` drops the others after the server counted
 * them against the limit, and a page cut short would look like the last one.
 */
export function auditKindActions(kind: AuditKind): AuditAction[] {
  const actions = Object.keys(KIND_OF_ACTION) as AuditAction[]
  return kind === 'all' ? actions : actions.filter((action) => KIND_OF_ACTION[action] === kind)
}

type Param = string | string[] | undefined

export function parseAuditKind(value: Param): AuditKind {
  return AUDIT_KINDS.find((kind) => kind === value) ?? 'all'
}

export function parseBefore(value: Param): string | undefined {
  return typeof value === 'string' && /^[0-9a-f]{24}$/.test(value) ? value : undefined
}

export function auditHref(kind: AuditKind, before?: string): string {
  const query = new URLSearchParams()
  if (kind !== 'all') query.set(KIND_PARAM, kind)
  if (before) query.set(BEFORE_PARAM, before)
  return query.size > 0 ? `${ROUTES.audit.href}?${query}` : ROUTES.audit.href
}

export interface AuditDay {
  title: string
  entries: (AuditLogEntry & { time: string })[]
}

export function groupByDay(entries: AuditLogEntry[], now: Date): AuditDay[] {
  const byDay = Map.groupBy(entries, (entry) => formatDayTitle(entry.at, now))
  return [...byDay].map(([title, ofDay]) => ({
    title,
    entries: ofDay.map((entry) => ({ ...entry, time: formatTime(entry.at) })),
  }))
}

/** By entry id, the save each settings entry changed. `log` is newest first. */
export function previousSettings(log: AuditLogEntry[]): Map<string, AuditLogEntry> {
  const saves = log.filter(({ action, ok }) => action === 'saveSettings' && ok)
  return new Map(saves.slice(1).map((previous, i) => [saves[i].id, previous]))
}
