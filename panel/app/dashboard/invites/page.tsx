import { ReadFailed } from '@/components/read-failed'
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
        <ReadFailed>
          As chaves continuam as mesmas, e voltam a criar contas quando o banco responder.
        </ReadFailed>
      </>
    )
  }

  const now = new Date().getTime()
  return (
    <AccessKeys keys={invites.map((invite) => accessKeyRow(invite, now))} directory={directory} />
  )
}
