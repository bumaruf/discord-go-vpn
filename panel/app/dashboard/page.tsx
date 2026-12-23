import { PeriodSelect } from '@/components/period-select'
import { PageHeader } from '@/components/ui/page-header'
import { monthlyQuotaGb, serverName, wireguardPort } from '@/lib/env'
import { readOverview } from '@/lib/overview'
import { requireAdminPage } from '@/lib/require-admin'
import { findServerUsage } from '@/lib/usage'
import { parseUsagePeriod, USAGE_PERIOD_PARAM } from '@/lib/usage-period'
import { Overview } from './overview'
import { ROUTES } from './routes'

export const dynamic = 'force-dynamic'

export default async function OverviewPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>
}) {
  await requireAdminPage()
  const param = (await searchParams)[USAGE_PERIOD_PARAM]
  const period = parseUsagePeriod(typeof param === 'string' ? param : undefined)
  const [{ month, selected }, counts] = await Promise.all([findServerUsage(period), readOverview()])

  return (
    <>
      <PageHeader
        title={ROUTES.overview.title}
        description={`Tráfego ao vivo e consumo do servidor ${serverName()}, com WireGuard na porta ${wireguardPort()}.`}
        actions={<PeriodSelect refetch />}
      />
      <Overview
        period={period}
        usage={selected}
        month={month}
        quotaGb={monthlyQuotaGb()}
        counts={counts}
      />
    </>
  )
}
