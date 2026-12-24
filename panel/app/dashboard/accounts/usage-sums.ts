import type { UsageFromDatabase, UsageSummary } from '@/lib/usage'

type Days = UsageSummary['days']

function summarize(days: Days): UsageSummary {
  return {
    days,
    totalRx: days.reduce((sum, day) => sum + day.rxBytes, 0),
    totalTx: days.reduce((sum, day) => sum + day.txBytes, 0),
  }
}

/** `null` when any part is: a smaller sum would pass for the whole usage. */
export function sumUsage(parts: UsageFromDatabase[]): UsageFromDatabase {
  const byDay = new Map<string, Days[number]>()
  for (const part of parts) {
    if (!part) return null
    for (const { day, rxBytes, txBytes } of part.days) {
      const sum = byDay.get(day) ?? { day, rxBytes: 0, txBytes: 0 }
      byDay.set(day, { day, rxBytes: sum.rxBytes + rxBytes, txBytes: sum.txBytes + txBytes })
    }
  }
  return summarize([...byDay.values()].sort((a, b) => a.day.localeCompare(b.day)))
}

export function lastDays(summary: UsageSummary, count: number): UsageSummary {
  return summarize(summary.days.slice(-count))
}
