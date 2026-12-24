import { UNNAMED_DEVICE } from '@/lib/device-name'
import type { AuditAction } from '@/lib/audit'
import { accountSummary, type AccountView } from '@/lib/account-view'
import type { ListedDevice } from '@/lib/listed-devices'
import { formatMomentInSentence, formatSeen } from '@/lib/dates'
import { joinNames } from '../join-names'
import type { HistoryEvent } from './history'

export interface ConnectionProblem {
  tone: 'warning' | 'error'
  title: string
  description: string
  /** Reactivate the account, or unblock these devices. */
  fix: 'reactivate' | ListedDevice[]
}

/** Why the account can't connect, and what fixes it. `events` is `null` when the history is unknown. */
export function connectionProblem(
  account: AccountView,
  events: HistoryEvent[] | null,
  now = new Date(),
): ConnectionProblem | null {
  if (account.problem === null) return null

  if (account.problem === 'suspended') {
    const event = latest(events, 'suspendAccount', account.id)
    const when = event && formatMomentInSentence(event.at, now)
    const who = event?.actor ? `${event.actor} suspendeu esta conta` : 'Ela foi suspensa'
    return {
      tone: 'error',
      title: 'Conta suspensa',
      description: `${when ? `${who} ${when}. ` : ''}Ela só volta a entrar quando você reativar.`,
      fix: 'reactivate',
    }
  }

  const blocked = account.devices.filter((device) => device.blockedAt)
  const names = joinNames(blocked.map((device) => device.name || UNNAMED_DEVICE))
  const cutOff = account.problem === 'all-blocked' && !account.connected
  const verb = blocked.length === 1 ? 'não consegue conectar' : 'não conseguem conectar'
  return {
    tone: cutOff ? 'error' : 'warning',
    title: cutOff ? `${account.name} não consegue conectar` : `${names} ${verb}`,
    description: `${whoBlocked(blocked, names, events, now)} No app aparece que o dispositivo foi bloqueado pelo administrador.`,
    fix: blocked,
  }
}

function whoBlocked(
  blocked: ListedDevice[],
  names: string,
  events: HistoryEvent[] | null,
  now: Date,
): string {
  const [device, ...others] = blocked
  if (others.length > 0) return `Os dispositivos ${names} estão bloqueados.`

  const when = formatMomentInSentence(device.blockedAt!, now)
  const actor = latest(events, 'blockDevice', device.id)?.actor
  return actor
    ? `${actor} bloqueou ${names} ${when}.`
    : `O dispositivo ${names} foi bloqueado ${when}.`
}

/** `events` come newest first. */
function latest(events: HistoryEvent[] | null, action: AuditAction, target: string) {
  return events?.find((event) => event.ok && event.action === action && event.target === target)
}

export function statusLine(account: AccountView, now = new Date()): string {
  if (account.problem === 'suspended') return 'Suspensa · não entra no app, no túnel nem nas salas'
  if (account.connected) {
    return `Conectada · ${accountSummary(account).replace(/^Salas/, 'salas')}`
  }
  if (account.problem === 'all-blocked') {
    return account.devices.length === 1
      ? 'Desconectada · o único dispositivo está bloqueado'
      : 'Desconectada · todos os dispositivos estão bloqueados'
  }
  return account.lastSeenAt
    ? `Desconectada · vista ${formatSeen(account.lastSeenAt, now)}`
    : 'Desconectada · nunca usou o túnel do Discord'
}
