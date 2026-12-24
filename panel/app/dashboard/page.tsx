import { readAudit } from '@/lib/audit'
import { auditNames, auditText } from '@/lib/audit-text'
import { readDirectory } from '@/lib/directory'
import { monthlyQuotaGb } from '@/lib/env'
import { GB } from '@/lib/format'
import { readInvites } from '@/lib/invites'
import { readOverview } from '@/lib/overview'
import { requireAdminPage } from '@/lib/require-admin'
import { findAccountUsage, findServerUsage } from '@/lib/usage'
import { parseUsagePeriod, USAGE_PERIOD_PARAM } from '@/lib/usage-period'
import { Overview } from './overview/overview'
import { formatMoment } from '@/lib/dates'
import { auditSentence } from './overview/rules'

export const dynamic = 'force-dynamic'

const RECENT_ACTIONS = 3

export default async function OverviewPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>
}) {
  const admin = await requireAdminPage()
  const param = (await searchParams)[USAGE_PERIOD_PARAM]
  const period = parseUsagePeriod(typeof param === 'string' ? param : undefined)
  const [{ month, selected }, accountUsage, counts, directory, entries, invites] =
    await Promise.all([
      findServerUsage(period),
      findAccountUsage(period),
      readOverview(),
      readDirectory(),
      readAudit({ limit: RECENT_ACTIONS }),
      readInvites(),
    ])

  // Without the names the entries would read as if everything in them had been removed.
  const names = directory && invites && auditNames(directory.accounts, directory.devices, invites)
  const now = new Date()
  const quotaGb = monthlyQuotaGb()

  return (
    <Overview
      selfId={admin.id}
      directory={directory}
      month={month}
      quotaBytes={quotaGb && quotaGb * GB}
      counts={counts}
      actions={
        (names &&
          entries?.map((entry) => ({
            id: entry.id,
            sentence: auditSentence(entry, auditText(entry, names), names.accounts, admin.id),
            when: formatMoment(entry.at, now),
            ok: entry.ok,
          }))) ??
        null
      }
      period={period}
      usage={selected}
      accountUsage={accountUsage}
    />
  )
}
