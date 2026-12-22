import { CircleAlert } from 'lucide-react'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { PageHeader } from '@/components/ui/page-header'
import { readInvites, type Invite } from '@/lib/invites'
import { requestOrigin } from '@/lib/request-origin'
import { signupLinkUrl } from '@/lib/signup-links'
import { ROUTES } from '../routes'
import { SignupLinkList, type SignupLinkRow, type SignupLinkState } from './signup-link-list'

export const dynamic = 'force-dynamic'

const shortDate = new Intl.DateTimeFormat('pt-BR', { dateStyle: 'short' })

export default async function InvitesPage() {
  const invites = await readInvites()

  if (!invites) {
    return (
      <>
        <PageHeader title={ROUTES.invites.title} />
        <Alert variant="destructive">
          <CircleAlert />
          <AlertTitle>O banco não respondeu</AlertTitle>
          <AlertDescription>
            Os convites existentes continuam valendo: o servidor não depende desta tela para
            autorizar ninguém. Recarregue a página para tentar de novo.
          </AlertDescription>
        </Alert>
      </>
    )
  }

  const origin = await requestOrigin()
  const now = new Date().getTime()
  return (
    <SignupLinkList
      links={invites
        .filter((invite) => invite.code)
        .map((invite) => signupRow(invite, origin, now))}
    />
  )
}

function signupState(invite: Invite, now: number): SignupLinkState {
  if (!invite.active) return 'revoked'
  if (invite.expiresAt && invite.expiresAt.getTime() <= now) return 'expired'
  if (invite.maxSignups !== null && invite.signupCount >= invite.maxSignups) return 'full'
  return 'active'
}

function signupRow(invite: Invite, origin: string, now: number): SignupLinkRow {
  return {
    id: invite.id,
    label: invite.label,
    url: signupLinkUrl(origin, invite.code ?? ''),
    group: invite.kind === 'global',
    signups: invite.signupCount,
    maxSignups: invite.maxSignups,
    expires: invite.expiresAt ? shortDate.format(invite.expiresAt) : null,
    state: signupState(invite, now),
  }
}
