import { volumeText } from '@/lib/format'
import Link from 'next/link'
import { ChartNotice, DailyBars, NoUsageNotice } from '@/components/charts/daily-bars'
import { TrafficLegend } from '@/components/charts/traffic-series'
import { PeriodSelect } from '@/components/period-select'
import { Section } from '@/components/ui/section'
import { accountName } from '@/lib/account-name'
import type { Account } from '@/lib/accounts'
import type { AccountUsage, UsageFromDatabase } from '@/lib/usage'
import { usagePeriodPhrase, type UsagePeriod } from '@/lib/usage-period'
import { accountHref } from '../routes'
import { usageRanking, type RankingRow } from './rules'

export function ServerUsage({
  period,
  usage,
  accountUsage,
  accounts,
  down,
}: {
  period: UsagePeriod
  usage: UsageFromDatabase
  accountUsage: AccountUsage[] | null
  accounts: Account[]
  /** Another period can't be read then, and asking would lose the one on screen. */
  down: boolean
}) {
  const total = usage ? usage.totalRx + usage.totalTx : 0

  return (
    <Section title="Consumo" aside={<PeriodSelect disabled={down} />}>
      <div className="rounded-xl border bg-card p-4">
        {usage === null ? (
          <ChartNotice message="O banco não respondeu, então o histórico está indisponível." />
        ) : total === 0 ? (
          <NoUsageNotice period={period} />
        ) : (
          <div className="grid items-start gap-6 lg:grid-cols-[minmax(0,1.75fr)_minmax(0,1fr)]">
            <div className="flex min-w-0 flex-col gap-4">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <p className="flex items-baseline gap-2 tabular-nums">
                  <span className="text-[22px]/7 font-semibold tracking-tight">
                    {volumeText(total)}
                  </span>
                  <span className="text-[13px] text-muted-foreground">
                    {usagePeriodPhrase(period)}
                  </span>
                </p>
                <TrafficLegend />
              </div>
              <DailyBars summary={usage} legend={false} />
            </div>
            <Ranking
              rows={
                accountUsage &&
                usageRanking(
                  accountUsage,
                  new Map(accounts.map((account) => [account.id, accountName(account)])),
                  total,
                )
              }
            />
          </div>
        )}
      </div>
    </Section>
  )
}

function Ranking({ rows }: { rows: RankingRow[] | null }) {
  return (
    <div className="flex min-w-0 flex-col gap-3.5">
      <h3 className="text-[13px]/[18px] font-medium text-muted-foreground">Quem mais usou</h3>
      {rows ? (
        <ul className="flex flex-col gap-3">
          {rows.map((row) => (
            <li key={row.accountId ?? row.label} className="relative flex flex-col gap-[5px]">
              <div className="flex items-center gap-2 text-[13px]/[18px]">
                {row.accountId ? (
                  <Link
                    href={accountHref(row.accountId)}
                    className="min-w-0 flex-1 truncate rounded outline-none after:absolute after:-inset-y-1.5 after:inset-x-0 hover:underline focus-visible:ring-2 focus-visible:ring-ring"
                  >
                    {row.label}
                  </Link>
                ) : (
                  <span className="min-w-0 flex-1 truncate">{row.label}</span>
                )}
                <span className="text-muted-foreground tabular-nums">{volumeText(row.bytes)}</span>
              </div>
              <div
                aria-hidden
                className="h-1.5 rounded-r-[3px] bg-faint"
                style={{ width: `${row.percent}%` }}
              />
            </li>
          ))}
        </ul>
      ) : (
        <p className="text-[13px] text-muted-foreground">O banco não respondeu.</p>
      )}
    </div>
  )
}
