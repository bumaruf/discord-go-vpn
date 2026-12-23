import { CircleAlert } from 'lucide-react'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { PageHeader } from '@/components/ui/page-header'
import { accessKeys } from '@/lib/access-keys'
import { readInvites, type Invite } from '@/lib/invites'
import { requireAdminPage } from '@/lib/require-admin'
import { ROUTES } from '../routes'
import { AccessKeyList, type AccessKeyRow, type AccessKeyState } from './access-key-list'

export const dynamic = 'force-dynamic'

const shortDate = new Intl.DateTimeFormat('pt-BR', { dateStyle: 'short' })

export default async function InvitesPage() {
  await requireAdminPage()
  const invites = await readInvites()

  if (!invites) {
    return (
      <>
        <PageHeader title={ROUTES.invites.title} />
        <Alert variant="destructive">
          <CircleAlert />
          <AlertTitle>O banco não respondeu</AlertTitle>
          <AlertDescription>
            As chaves existentes continuam valendo: o servidor não depende desta tela para autorizar
            ninguém. Recarregue a página para tentar de novo.
          </AlertDescription>
        </Alert>
      </>
    )
  }

  const now = new Date().getTime()
  return <AccessKeyList keys={accessKeys(invites).map((invite) => accessKeyRow(invite, now))} />
}

function accessKeyState(invite: Invite, now: number): AccessKeyState {
  if (!invite.active) return 'revoked'
  if (invite.expiresAt && invite.expiresAt.getTime() <= now) return 'expired'
  if (invite.maxSignups !== null && invite.signupCount >= invite.maxSignups) return 'full'
  return 'active'
}

function accessKeyRow(invite: Invite & { code: string }, now: number): AccessKeyRow {
  return {
    id: invite.id,
    label: invite.label,
    value: invite.code,
    group: invite.kind === 'global',
    signups: invite.signupCount,
    maxSignups: invite.maxSignups,
    expires: invite.expiresAt ? shortDate.format(invite.expiresAt) : null,
    state: accessKeyState(invite, now),
  }
}
