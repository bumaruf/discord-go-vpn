import { PageHeader } from '@/components/ui/page-header'
import { readDirectory } from '@/lib/directory'
import { requireAdminPage } from '@/lib/require-admin'
import { findAccountUsage } from '@/lib/usage'
import { ROUTES } from '../routes'
import { AccountList } from './account-list'
import { ConnectedDevices } from './connected-devices'
import { DatabaseDown } from './database-down'

export const dynamic = 'force-dynamic'

export default async function AccountsPage() {
  const admin = await requireAdminPage()
  const [directory, usage] = await Promise.all([readDirectory(), findAccountUsage('30d')])

  if (!directory) {
    return (
      <>
        <PageHeader title={ROUTES.accounts.title} />
        <DatabaseDown>
          As contas continuam entrando normalmente. Abaixo está só quem usa o túnel do Discord
          agora, que vem direto do servidor.
        </DatabaseDown>
        <ConnectedDevices />
      </>
    )
  }

  const bytes = (usage ?? []).map((u) => [u.accountId, u.download + u.upload] as const)
  return <AccountList directory={directory} usage={Object.fromEntries(bytes)} selfId={admin.id} />
}
