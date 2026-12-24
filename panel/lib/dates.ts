// Pinned: the Worker renders in UTC what the browser renders again in the admin's own zone.
const TIME_ZONE = 'America/Sao_Paulo'

const DAY_MS = 86_400_000

const format = (options: Intl.DateTimeFormatOptions, locale = 'pt-BR') =>
  new Intl.DateTimeFormat(locale, { timeZone: TIME_ZONE, ...options })

const time = format({ hour: '2-digit', minute: '2-digit' })
export const dayMonth = format({ day: '2-digit', month: '2-digit' })
const fullDay = format({ day: '2-digit', month: '2-digit', year: 'numeric' })
const isoDay = format({ day: '2-digit', month: '2-digit', year: 'numeric' }, 'en-CA')

/** Calendar days between the two, so last night is yesterday. */
function daysAgo(date: Date, now: Date): number {
  const days = (Date.parse(isoDay.format(now)) - Date.parse(isoDay.format(date))) / DAY_MS
  return Math.max(days, 0)
}

function recentDay(date: Date, now: Date): 'hoje' | 'ontem' | null {
  const days = daysAgo(date, now)
  return days === 0 ? 'hoje' : days === 1 ? 'ontem' : null
}

/** "14/12", with the year only when it is another. */
export function formatShortDay(at: string | Date, now = new Date()): string {
  const date = new Date(at)
  const sameYear = isoDay.format(date).slice(0, 4) === isoDay.format(now).slice(0, 4)
  return (sameYear ? dayMonth : fullDay).format(date)
}

/** "14:18" */
export function formatTime(at: string | Date): string {
  return time.format(new Date(at))
}

/** "hoje, 11:08" */
export function formatMoment(at: string | Date, now = new Date()): string {
  const date = new Date(at)
  return `${recentDay(date, now) ?? formatShortDay(date, now)}, ${time.format(date)}`
}

/** "Hoje", "Ontem, 23/12" or "22/12", to head what happened on it. */
export function formatDayTitle(date: Date, now: Date): string {
  const recent = recentDay(date, now)
  if (recent === 'hoje') return 'Hoje'
  return recent === 'ontem' ? `Ontem, ${dayMonth.format(date)}` : formatShortDay(date, now)
}

/** "hoje às 11:08", to follow a verb. */
export function formatMomentInSentence(iso: string, now = new Date()): string {
  const date = new Date(iso)
  const at = time.format(date)
  const day = recentDay(date, now) ?? `em ${formatShortDay(date, now)}`
  return `${day} ${at.startsWith('01') ? 'à' : 'às'} ${at}`
}

/** The time while it is recent, and only the days after that. */
export function formatSeen(iso: string | undefined, now = new Date()): string {
  if (!iso) return 'nunca'
  const days = daysAgo(new Date(iso), now)
  return days < 2 ? formatMoment(iso, now) : `há ${days} dias`
}

/** "14/12/2026" */
export function formatDay(date: string | Date): string {
  return fullDay.format(new Date(date))
}
