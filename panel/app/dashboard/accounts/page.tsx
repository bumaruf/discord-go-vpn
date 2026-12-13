import { CircleAlert } from 'lucide-react'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { PageHeader } from '@/components/ui/page-header'
import { listAccounts } from '@/lib/accounts'
import { listRecentInvites } from '@/lib/invites'
import { requireAdmin } from '@/lib/require-admin'
import { ROUTES } from '../routes'
import { AccountList, type AccountRow } from './account-list'

export const dynamic = 'force-dynamic'

const shortDate = new Intl.DateTimeFormat('pt-BR', { dateStyle: 'short' })

export default async function AccountsPage() {
  const admin = await requireAdmin()
  const rows = await loadAccountRows()

  if (!rows) {
    return (
      <>
        <PageHeader title={ROUTES.accounts.title} />
        <Alert variant="destructive">
          <CircleAlert />
          <AlertTitle>O banco não respondeu</AlertTitle>
          <AlertDescription>
            As contas continuam entrando normalmente. Recarregue a página para tentar de novo.
          </AlertDescription>
        </Alert>
      </>
    )
  }

  return <AccountList accounts={rows} selfId={admin.ok ? admin.user.id : ''} />
}

async function loadAccountRows(): Promise<AccountRow[] | null> {
  try {
    const [accounts, invites] = await Promise.all([listAccounts(), listRecentInvites()])
    const inviteLabels = new Map(invites.map((invite) => [invite.id, invite.label]))
    return accounts.map((account) => ({
      id: account.id,
      email: account.email,
      nickname: account.nickname,
      admin: account.role === 'admin',
      suspended: account.suspended,
      createdAt: shortDate.format(account.createdAt),
      invite: account.inviteId ? (inviteLabels.get(account.inviteId) ?? 'Convite removido') : null,
      roomsOnline: account.roomsOnline,
    }))
  } catch (error) {
    console.error('failed to list accounts', error)
    return null
  }
}
