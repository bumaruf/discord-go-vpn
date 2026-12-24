import { readProvisiond } from './provisiond'
import { USAGE_PERIOD_DAYS, type UsagePeriod } from './usage-period'

// Sums the per-device deltas the collector stores, not WireGuard counters, which reset on every
// lease; that is what lets a device's history span its leases.

/** GET /admin/usage (testdata/contracts/panel-usage.json): days without traffic are absent. */
export interface UsageResponse {
  days: { day: string; rx_bytes: number; tx_bytes: number }[]
}

/** GET /admin/usage/accounts (testdata/contracts/panel-account-usage.json). */
export interface AccountUsageResponse {
  accounts: { account_id: string; rx_bytes: number; tx_bytes: number }[]
}

/** In bytes, as the person sees it: the server's tx is their download. */
export interface AccountUsage {
  accountId: string
  download: number
  upload: number
}

interface DailyUsage {
  /** `YYYY-MM-DD`. */
  day: string
  rxBytes: number
  txBytes: number
}

export interface UsageSummary {
  /** Every day of the requested range, oldest first, with zeros for days without traffic. */
  days: DailyUsage[]
  totalRx: number
  totalTx: number
}

/** `null` when the database didn't answer, so the page says so instead of showing zeros. */
export type UsageFromDatabase = UsageSummary | null

export interface ServerUsage {
  /** From the 1st of the current UTC month to today, whatever the period: the quota is monthly. */
  month: UsageFromDatabase
  /** The period the admin picked. */
  selected: UsageFromDatabase
}

/** Earlier than any usage, since provisiond's route requires a first day. */
const ALL_TIME_FROM = '2000-01-01'

function isoDay(date: Date): string {
  return date.toISOString().slice(0, 10)
}

/** From `first` to today, in UTC like the collector's days. */
function daysSince(first: Date): string[] {
  const today = isoDay(new Date())
  const days: string[] = []

  for (const d = new Date(first); isoDay(d) <= today; d.setUTCDate(d.getUTCDate() + 1)) {
    days.push(isoDay(d))
  }
  return days
}

function lastDays(count: number): string[] {
  const first = new Date()
  first.setUTCDate(first.getUTCDate() - (count - 1))
  return daysSince(first)
}

function firstDayOf(period: UsagePeriod): string {
  return period === 'all' ? ALL_TIME_FROM : lastDays(USAGE_PERIOD_DAYS[period])[0]
}

/** `rows` are oldest first, so `all` starts at the first day that had usage. */
function periodDays(period: UsagePeriod, rows: DailyUsage[]): string[] {
  if (period !== 'all') return lastDays(USAGE_PERIOD_DAYS[period])
  return daysSince(rows.length > 0 ? new Date(`${rows[0].day}T00:00:00Z`) : new Date())
}

function monthDays(): string[] {
  const first = new Date()
  first.setUTCDate(1)
  return daysSince(first)
}

function summarize(days: string[], rows: DailyUsage[]): UsageSummary {
  const byDay = new Map(rows.map((row) => [row.day, row]))
  const filled = days.map((day) => byDay.get(day) ?? { day, rxBytes: 0, txBytes: 0 })

  return {
    days: filled,
    totalRx: filled.reduce((a, d) => a + d.rxBytes, 0),
    totalTx: filled.reduce((a, d) => a + d.txBytes, 0),
  }
}

async function usageSince(from: string, device?: string): Promise<DailyUsage[]> {
  const query = new URLSearchParams({ from, ...(device ? { device } : {}) })
  const { days } = await readProvisiond<UsageResponse>(`/admin/usage?${query}`)
  return days.map((d) => ({ day: d.day, rxBytes: d.rx_bytes, txBytes: d.tx_bytes }))
}

/** `identity` is the device id. */
export async function findDeviceUsage(
  identity: string,
  period: UsagePeriod,
): Promise<UsageFromDatabase> {
  try {
    const rows = await usageSince(firstDayOf(period), identity)
    return summarize(periodDays(period, rows), rows)
  } catch (error) {
    console.error('failed to read device usage', error)
    return null
  }
}

/** One request covers both ranges: the month and the period overlap. */
export async function findServerUsage(period: UsagePeriod): Promise<ServerUsage> {
  const month = monthDays()
  const from = firstDayOf(period)
  try {
    const rows = await usageSince(month[0] < from ? month[0] : from)
    return { month: summarize(month, rows), selected: summarize(periodDays(period, rows), rows) }
  } catch (error) {
    console.error('failed to read server usage', error)
    return { month: null, selected: null }
  }
}

/** The largest total first; an account without usage in the period is absent. */
export async function findAccountUsage(period: UsagePeriod): Promise<AccountUsage[] | null> {
  const query = new URLSearchParams({ from: firstDayOf(period) })
  try {
    const { accounts } = await readProvisiond<AccountUsageResponse>(
      `/admin/usage/accounts?${query}`,
    )
    return accounts.map((a) => ({
      accountId: a.account_id,
      download: a.tx_bytes,
      upload: a.rx_bytes,
    }))
  } catch (error) {
    console.error('failed to read usage by account', error)
    return null
  }
}
