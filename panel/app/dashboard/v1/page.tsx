import { CircleAlert } from 'lucide-react'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { readDevices } from '@/lib/devices'
import { v1Invites, readInvites, type Invite } from '@/lib/invites'
import { readOverview } from '@/lib/overview'
import { requireAdminPage } from '@/lib/require-admin'
import { cutoffView } from './cutoff'
import { InviteList } from './invite-list'
import type { InviteRow } from './invite-table-row'

export const dynamic = 'force-dynamic'

const shortDate = new Intl.DateTimeFormat('pt-BR', { dateStyle: 'short' })

export default async function V1InvitesPage() {
  await requireAdminPage()
  const [invites, directory, overview] = await Promise.all([
    readInvites(),
    readDevices(),
    readOverview(),
  ])

  if (!invites) {
    return (
      <Alert variant="destructive">
        <CircleAlert />
        <AlertTitle>O banco não respondeu</AlertTitle>
        <AlertDescription>
          A lista de tokens volta quando ele responder. Recarregue a página para tentar de novo.
        </AlertDescription>
      </Alert>
    )
  }

  const row = (invite: Invite): InviteRow => ({
    id: invite.id,
    label: invite.label,
    kind: invite.kind,
    status: invite.active ? 'active' : 'revoked',
    createdAt: shortDate.format(invite.createdAt),
    deviceCount: invite.deviceCount,
    maxLeases: invite.maxLeases,
  })

  return (
    <InviteList
      devices={directory?.devices ?? null}
      invites={v1Invites(invites).map(row)}
      working={cutoffView(overview?.legacy_cutoff, new Date()).working}
    />
  )
}
