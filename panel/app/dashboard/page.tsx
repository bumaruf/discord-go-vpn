import { PageHeader } from '@/components/ui/page-header'
import { monthlyQuotaGb, serverName, wireguardPort } from '@/lib/env'
import { readOverview } from '@/lib/overview'
import { findServerUsage } from '@/lib/usage'
import { Overview } from './overview'
import { ROUTES } from './routes'

export const dynamic = 'force-dynamic'

export default async function OverviewPage() {
  const [{ month, history }, counts] = await Promise.all([findServerUsage(), readOverview()])

  return (
    <>
      <PageHeader
        title={ROUTES.overview.title}
        description={`Tráfego ao vivo e consumo do servidor ${serverName()}, com WireGuard na porta ${wireguardPort()}.`}
      />
      <Overview month={month} history={history} quotaGb={monthlyQuotaGb()} counts={counts} />
    </>
  )
}
