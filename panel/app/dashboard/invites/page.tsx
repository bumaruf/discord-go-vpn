import { Notice } from '@/components/ui/notice'
import { PageHeader } from '@/components/ui/page-header'
import { readDirectory } from '@/lib/directory'
import { readInvites } from '@/lib/invites'
import { requireAdminPage } from '@/lib/require-admin'
import { ROUTES } from '../routes'
import { AccessKeys } from './access-keys'
import { accessKeyRow } from './access-key-view'

export const dynamic = 'force-dynamic'

export default async function InvitesPage() {
  await requireAdminPage()
  const [invites, directory] = await Promise.all([readInvites(), readDirectory()])

  if (!invites) {
    return (
      <>
        <PageHeader title={ROUTES.invites.title} />
        <Notice tone="error" title="O banco não respondeu">
          As chaves existentes continuam valendo: o servidor não depende desta tela para autorizar
          ninguém. Recarregue a página para tentar de novo.
        </Notice>
      </>
    )
  }

  const now = new Date().getTime()
  return (
    <AccessKeys keys={invites.map((invite) => accessKeyRow(invite, now))} directory={directory} />
  )
}
