import type { StatusTone } from '@/components/ui/status-dot'
import type { AuditLogEntry } from '@/lib/audit'
import type { AuditText } from '@/lib/audit-text'
import { formatVolume } from '@/lib/format'
import type { AccountUsage } from '@/lib/usage'

interface Capacity {
  used: number
  /** 0 when the server didn't report one. */
  limit: number
}

export interface ServerState {
  /** `waiting` until the first snapshot arrives or the panel gives up on it. */
  link: 'live' | 'waiting' | 'down'
  /** "há 2 min", once the server is down; `null` when there is no snapshot to count from. */
  silentFor: string | null
  /** "14:18" */
  lastSnapshotAt: string | null
  databaseAnswers: boolean
  /** `null` without the database, which is what says whose each device is. */
  connectedAccounts: number | null
  connectedDevices: number
  tunnels: Capacity
  /** In bytes; `null` when no quota is set or the database didn't answer. */
  monthTraffic: Capacity | null
}

export interface OverviewNotice {
  kind: 'server' | 'database' | 'tunnels' | 'quota'
  tone: 'warning' | 'error'
  title: string
  text: string
}

const WARNING_PERCENT = 90

export function percentOf({ used, limit }: Capacity): number {
  return limit > 0 ? (used / limit) * 100 : 0
}

export function isNearLimit(capacity: Capacity | null): capacity is Capacity {
  return capacity !== null && percentOf(capacity) >= WARNING_PERCENT
}

export function overviewHeadline(state: ServerState): { tone: StatusTone; text: string } {
  if (state.link === 'down') {
    const text = 'O servidor não responde'
    return { tone: 'blocked', text: state.silentFor ? `${text} ${state.silentFor}` : text }
  }
  if (state.link === 'waiting') return { tone: 'offline', text: 'Conectando ao servidor' }

  const { tone, text } = serverCondition(state)
  return { tone, text: `${text} · ${whoIsConnected(state)}` }
}

function serverCondition(state: ServerState): { tone: StatusTone; text: string } {
  if (!state.databaseAnswers) return { tone: 'blocked', text: 'O banco não respondeu' }
  if (isNearLimit(state.tunnels)) {
    const full = percentOf(state.tunnels) >= 100
    return { tone: 'idle', text: full ? 'Túneis no limite' : 'Túneis quase no limite' }
  }
  if (isNearLimit(state.monthTraffic)) {
    const over = percentOf(state.monthTraffic) >= 100
    return { tone: 'idle', text: over ? 'Cota do mês esgotada' : 'Cota do mês quase no fim' }
  }
  return { tone: 'online', text: 'Tudo no ar' }
}

function whoIsConnected({ connectedAccounts, connectedDevices }: ServerState): string {
  if (connectedAccounts !== null) {
    if (connectedAccounts === 0) return 'nenhuma conta conectada'
    return connectedAccounts === 1 ? '1 conta conectada' : `${connectedAccounts} contas conectadas`
  }
  if (connectedDevices === 0) return 'nenhum dispositivo conectado'
  return connectedDevices === 1
    ? '1 dispositivo conectado'
    : `${connectedDevices} dispositivos conectados`
}

/** Only what the admin can act on. A silent server hides the rest, which can't be known then. */
export function overviewNotices(state: ServerState): OverviewNotice[] {
  if (state.link === 'waiting') return []
  if (state.link === 'down') return [serverNotice(state.lastSnapshotAt)]

  const notices: OverviewNotice[] = []
  if (!state.databaseAnswers) {
    notices.push({
      kind: 'database',
      tone: 'error',
      title: 'O banco não respondeu',
      text: 'Quem está conectado continua. Contas, consumo e ações voltam quando ele responder; o que é ao vivo vem direto do servidor.',
    })
  }
  if (isNearLimit(state.tunnels)) {
    const { used, limit } = state.tunnels
    const consequence =
      used >= limit
        ? 'Quem tentar conectar agora fica de fora.'
        : `Quando chegar a ${limit}, quem tentar conectar fica de fora.`
    notices.push({
      kind: 'tunnels',
      tone: 'warning',
      title: `${used} de ${limit} túneis do Discord em uso`,
      text: `${consequence} Esse limite é fixo na instalação.`,
    })
  }
  if (isNearLimit(state.monthTraffic)) {
    notices.push({
      kind: 'quota',
      tone: 'warning',
      title: `${volume(state.monthTraffic.used)} de ${volume(state.monthTraffic.limit)} da cota do mês`,
      text: 'O Shade não corta ninguém ao passar da cota. A contagem recomeça no dia 1º.',
    })
  }
  return notices
}

function serverNotice(lastSnapshotAt: string | null): OverviewNotice {
  const consequence = 'Quem está conectado começa a cair depois de uns 3 min sem resposta.'
  return {
    kind: 'server',
    tone: 'error',
    title: 'Não consigo falar com o servidor',
    text: lastSnapshotAt
      ? `${consequence} Abaixo está o último retrato, das ${lastSnapshotAt}.`
      : consequence,
  }
}

export function volume(bytes: number): string {
  const { value, unit } = formatVolume(bytes)
  return `${value} ${unit}`
}

export interface RankingRow {
  /** `null` when the row has no account page to open. */
  accountId: string | null
  label: string
  bytes: number
  /** Of the longest bar. */
  percent: number
}

const RANKED_ACCOUNTS = 5

/** The two readings are cached apart, so they can differ by a few seconds of traffic. */
const READING_TOLERANCE = 0.01

/** `accounts` comes largest first; `periodTotal` also has the traffic of no account. */
export function usageRanking(
  accounts: AccountUsage[],
  names: ReadonlyMap<string, string>,
  periodTotal: number,
): RankingRow[] {
  const used = accounts.map((a) => ({ ...a, bytes: a.download + a.upload }))
  const rows = used.slice(0, RANKED_ACCOUNTS).map(({ accountId, bytes }) => ({
    accountId: names.has(accountId) ? accountId : null,
    label: names.get(accountId) ?? 'Conta removida',
    bytes,
  }))

  const others = used.slice(RANKED_ACCOUNTS)
  if (others.length > 0) {
    rows.push({
      accountId: null,
      label: others.length === 1 ? 'Outra conta' : `Outras ${others.length} contas`,
      bytes: sum(others),
    })
  }

  const unassigned = periodTotal - sum(used)
  if (unassigned > periodTotal * READING_TOLERANCE) {
    rows.push({ accountId: null, label: 'Fora das contas', bytes: unassigned })
  }

  const longest = Math.max(...rows.map((row) => row.bytes), 1)
  return rows.map((row) => ({ ...row, percent: (row.bytes / longest) * 100 }))
}

function sum(rows: { bytes: number }[]): number {
  return rows.reduce((total, row) => total + row.bytes, 0)
}

/** "Você suspendeu a conta Iuri" */
export function auditSentence(
  entry: AuditLogEntry,
  { action, target }: AuditText,
  accountNames: Record<string, string>,
  selfId: string | undefined,
): string {
  const who = entry.actorId === selfId ? 'Você' : (accountNames[entry.actorId] ?? 'Alguém')
  const [verb, ...rest] = action.split(' ')
  const words = [verb.toLowerCase(), ...rest]
  // A target that is gone brings its own noun: "chave excluída".
  if (target.split(' ')[0] === words.at(-1)) words.pop()
  return [who, ...words, target].filter(Boolean).join(' ')
}

// Fixed, since the Worker that renders runs in UTC.
const TIME_ZONE = 'America/Sao_Paulo'
const clock = new Intl.DateTimeFormat('pt-BR', { timeZone: TIME_ZONE, timeStyle: 'short' })
const isoDay = new Intl.DateTimeFormat('en-CA', { timeZone: TIME_ZONE, dateStyle: 'short' })

export function formatClock(at: Date): string {
  return clock.format(at)
}

/** "hoje, 13:52" */
export function formatMoment(at: Date, now: Date): string {
  return `${dayName(isoDay.format(at), now)}, ${formatClock(at)}`
}

function dayName(day: string, now: Date): string {
  if (day === isoDay.format(now)) return 'hoje'
  if (day === isoDay.format(new Date(now.getTime() - 24 * 60 * 60 * 1000))) return 'ontem'
  const [year, month, date] = day.split('-')
  const short = `${date}/${month}`
  return isoDay.format(now).startsWith(year) ? short : `${short}/${year}`
}

const monthName = new Intl.DateTimeFormat('pt-BR', { month: 'long', timeZone: 'UTC' })

/** From the 1st to `lastDay` (`YYYY-MM-DD`). */
export function formatDaysOfMonth(lastDay: string): string {
  const date = new Date(`${lastDay}T00:00:00Z`)
  const day = date.getUTCDate()
  const month = monthName.format(date)
  return day === 1 ? `Só 1º de ${month}` : `De 1º a ${day} de ${month}`
}
