// Kept out of `usage.ts`, which is server-only, so client components can import it.

export const USAGE_PERIODS = ['today', '7d', '30d', 'all'] as const

export type UsagePeriod = (typeof USAGE_PERIODS)[number]

export const DEFAULT_USAGE_PERIOD: UsagePeriod = '30d'

/** The query string key every page reads the period from, so it follows the admin across them. */
export const USAGE_PERIOD_PARAM = 'period'

/** How many days each period spans, today included. `all` starts at the first day with usage. */
export const USAGE_PERIOD_DAYS: Record<Exclude<UsagePeriod, 'all'>, number> = {
  today: 1,
  '7d': 7,
  '30d': 30,
}

export const USAGE_PERIOD_LABELS: Record<UsagePeriod, string> = {
  today: 'Hoje',
  '7d': '7 dias',
  '30d': '30 dias',
  all: 'Desde o início',
}

/** Usage is stored per UTC day, which only the one-day period needs to say. */
const PHRASES: Record<UsagePeriod, string> = {
  today: 'hoje (dia em UTC)',
  '7d': 'nos últimos 7 dias',
  '30d': 'nos últimos 30 dias',
  all: 'desde o início',
}

/** Completes a sentence such as "Consumo de todos os dispositivos, …". */
export function usagePeriodPhrase(period: UsagePeriod): string {
  return PHRASES[period]
}

export function parseUsagePeriod(value: string | null | undefined): UsagePeriod {
  return USAGE_PERIODS.includes(value as UsagePeriod)
    ? (value as UsagePeriod)
    : DEFAULT_USAGE_PERIOD
}

/** Writes the period over `params`, leaving the default out. */
export function withUsagePeriod(params: URLSearchParams, period: UsagePeriod): URLSearchParams {
  const next = new URLSearchParams(params)
  if (period === DEFAULT_USAGE_PERIOD) next.delete(USAGE_PERIOD_PARAM)
  else next.set(USAGE_PERIOD_PARAM, period)
  return next
}
