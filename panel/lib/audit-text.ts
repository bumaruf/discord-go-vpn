import { accountName } from './account-name'
import type { Account } from './accounts'
import type { AuditAction, AuditEntry } from './audit'
import type { Device } from './devices'
import type { Invite } from './invites'
import type { ServerSettings } from './settings-limits'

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
  /** Empty for the settings, unless compared with an earlier entry. */
  target: string
  /** What came of it, when the entry tells: "Caíram 2 conexões". */
  result: string | null
}

export function auditNames(
  accounts: Pick<Account, 'id' | 'nickname' | 'email'>[],
  devices: Pick<Device, 'id' | 'accountId' | 'name'>[],
  invites: Pick<Invite, 'id' | 'label'>[],
): AuditNames {
  const byAccount = Object.fromEntries(accounts.map((a) => [a.id, accountName(a)]))
  return {
    accounts: byAccount,
    devices: Object.fromEntries(
      devices.map(({ id, accountId, name }) => {
        const owner = byAccount[accountId]
        return [id, `${name || 'sem nome'}${owner ? `, de ${owner}` : ''}`]
      }),
    ),
    invites: Object.fromEntries(invites.map(({ id, label }) => [id, label])),
  }
}

/** `stored`: the entry already holds the target's name. */
type TargetKind = 'account' | 'device' | 'invite' | 'stored' | 'settings'

const ACTIONS: Record<AuditAction, { words: string; target: TargetKind }> = {
  suspendAccount: { words: 'Suspendeu a conta', target: 'account' },
  reactivateAccount: { words: 'Reativou a conta', target: 'account' },
  setAccountRole: { words: 'Mudou o papel da conta', target: 'account' },
  blockDevice: { words: 'Bloqueou o dispositivo', target: 'device' },
  unblockDevice: { words: 'Desbloqueou o dispositivo', target: 'device' },
  createAccessKey: { words: 'Criou a chave', target: 'stored' },
  revokeInvite: { words: 'Revogou a chave', target: 'invite' },
  reactivateInvite: { words: 'Reativou a chave', target: 'invite' },
  deleteInvite: { words: 'Excluiu a chave', target: 'invite' },
  deleteRoom: { words: 'Apagou a sala', target: 'stored' },
  saveSettings: { words: 'Mudou as configurações', target: 'settings' },
}

/** `previous` is the settings entry saved before this one, to say what changed. */
export function auditText(entry: AuditEntry, names: AuditNames, previous?: AuditEntry): AuditText {
  const { words, target } = ACTIONS[entry.action]
  const text = {
    action: words,
    target: deletedKey(entry) ?? targetName(target, entry.target, names),
  }

  if (!entry.ok) return { ...text, result: failure(entry.detail) }
  if (target === 'settings') return { ...text, ...settingsChange(entry.detail, previous?.detail) }
  return { ...text, result: outcome(entry) }
}

function deletedKey({ action, detail }: AuditEntry): string | undefined {
  return action === 'deleteInvite' ? /^deleted (.+)$/.exec(detail)?.[1] : undefined
}

function targetName(kind: TargetKind, target: string, names: AuditNames): string {
  switch (kind) {
    case 'account':
      return names.accounts[target] ?? 'conta removida'
    case 'device':
      return names.devices[target] ?? 'dispositivo removido'
    case 'invite':
      return names.invites[target] ?? 'chave excluída'
    case 'stored':
      return target
    case 'settings':
      return ''
  }
}

function failure(detail: string): string | null {
  // Stored in English by the panel itself; provisiond's errors are already in Portuguese.
  if (detail === 'invite not found') return 'A chave já tinha sido excluída.'
  return detail || null
}

function outcome({ action, detail }: AuditEntry): string | null {
  if (action === 'createAccessKey') return newKey(detail)
  if (action === 'setAccountRole') return newRole(detail)

  const dropped = Number(/^disconnected (\d+)$/.exec(detail)?.[1] ?? 0)
  if (dropped === 0) return null
  return dropped === 1 ? 'Caiu 1 conexão' : `Caíram ${dropped} conexões`
}

function newRole(detail: string): string | null {
  if (detail === 'admin') return 'Agora: administrador'
  return detail === 'user' ? 'Agora: usuário' : null
}

const expiryDate = new Intl.DateTimeFormat('pt-BR', {
  timeZone: 'America/Sao_Paulo',
  dateStyle: 'short',
})

function newKey(detail: string): string | null {
  const [, kind, max, expires] =
    /^(individual|global) max (\d+|none) expires (never|\d{4}-\S+Z)$/.exec(detail) ?? []
  if (!kind) return null

  const people = kind === 'individual' ? 1 : max === 'none' ? null : Number(max)
  const size =
    people === null ? 'Sem limite de pessoas' : people === 1 ? '1 pessoa' : `${people} pessoas`
  const validity =
    expires === 'never' ? 'sem validade' : `vence em ${expiryDate.format(new Date(expires))}`
  return `${size}, ${validity}`
}

const ROOM_CREATION: Record<ServerSettings['room_creation'], string> = {
  everyone: 'qualquer conta',
  admins: 'só administradores',
}

const SETTINGS: { label: string; value: (settings: ServerSettings) => string }[] = [
  { label: 'quem cria salas', value: (s) => ROOM_CREATION[s.room_creation] },
  { label: 'salas por conta', value: (s) => String(s.rooms_per_account) },
  { label: 'pessoas por sala', value: (s) => String(s.default_max_members) },
  { label: 'dispositivos por conta', value: (s) => String(s.account_max_leases) },
]

function settingsChange(detail: string, before = ''): Pick<AuditText, 'target' | 'result'> {
  const saved = parseSettings(detail)
  if (!saved) return { target: '', result: null }

  const previous = parseSettings(before)
  if (!previous) {
    const values = SETTINGS.map(({ label, value }) => `${label}: ${value(saved)}`)
    return { target: '', result: capitalize(values.join('; ')) }
  }

  const changes = SETTINGS.flatMap(({ label, value }) => {
    const [from, to] = [value(previous), value(saved)]
    return from === to ? [] : [{ label, change: `de ${from} para ${to}` }]
  })
  if (changes.length === 0) return { target: '', result: 'Nada mudou' }
  return {
    target: capitalize(changes.map(({ label }) => label).join(', ')),
    result: capitalize(
      changes.length === 1
        ? changes[0].change
        : changes.map(({ label, change }) => `${label}: ${change}`).join('; '),
    ),
  }
}

function parseSettings(detail: string): ServerSettings | null {
  try {
    const settings = JSON.parse(detail) as ServerSettings | null
    const numbers = [
      settings?.rooms_per_account,
      settings?.default_max_members,
      settings?.account_max_leases,
    ]
    return settings && settings.room_creation in ROOM_CREATION && numbers.every(Number.isInteger)
      ? settings
      : null
  } catch {
    return null
  }
}

function capitalize(text: string): string {
  return text.charAt(0).toUpperCase() + text.slice(1)
}
