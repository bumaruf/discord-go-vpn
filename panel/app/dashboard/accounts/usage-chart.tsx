import { ChartNotice, DailyBars, NoUsageNotice } from '@/components/charts/daily-bars'
import type { UsageFromDatabase } from '@/lib/usage'
import { usagePeriodPhrase, type UsagePeriod } from '@/lib/usage-period'
import { formatUsage } from './format-usage'

export function UsageChart({ usage, period }: { usage: UsageFromDatabase; period: UsagePeriod }) {
  if (!usage) {
    return <ChartNotice message="O banco não respondeu, então o histórico está indisponível." />
  }
  const total = usage.totalRx + usage.totalTx
  if (total === 0) return <NoUsageNotice period={period} />

  return (
    <div className="flex flex-col gap-3.5">
      <p className="flex flex-wrap items-baseline gap-x-2 tabular-nums">
        <span className="text-[22px]/7 font-semibold tracking-tight">{formatUsage(total)}</span>
        <span className="text-[13px] text-muted-foreground">{usagePeriodPhrase(period)}</span>
      </p>
      <DailyBars summary={usage} className="h-[146px]" />
    </div>
  )
}
