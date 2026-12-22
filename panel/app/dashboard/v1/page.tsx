import { CircleAlert } from 'lucide-react'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { readDevices } from '@/lib/devices'
import { connectionTokens, readInvites, type Invite } from '@/lib/invites'
import { readOverview } from '@/lib/overview'
import { scopeOf } from '../peers/device-scope'
import { cutoffView } from './cutoff'
import { TokenList } from './token-list'
import type { TokenRow } from './token-table-row'

export const dynamic = 'force-dynamic'

const shortDate = new Intl.DateTimeFormat('pt-BR', { dateStyle: 'short' })

export default async function V1TokensPage() {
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

  // The server's own count includes the devices accounts have adopted, which left v1.
  const v1Devices = directory?.devices.filter((device) => scopeOf(device) === 'tokens')
  const row = (invite: Invite): TokenRow => ({
    id: invite.id,
    label: invite.label,
    kind: invite.kind,
    status: invite.active ? 'active' : 'revoked',
    createdAt: shortDate.format(invite.createdAt),
    deviceCount: v1Devices
      ? v1Devices.filter((device) => device.inviteId === invite.id).length
      : invite.deviceCount,
    maxLeases: invite.maxLeases,
  })

  return (
    <TokenList
      tokens={connectionTokens(invites).map(row)}
      working={cutoffView(overview?.legacy_cutoff, new Date()).working}
    />
  )
}
