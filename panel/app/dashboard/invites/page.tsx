import { CircleAlert } from 'lucide-react'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { PageHeader } from '@/components/ui/page-header'
import { listRecentInvites, type Invite } from '@/lib/invites'
import { readOverview } from '@/lib/overview'
import { requestOrigin } from '@/lib/request-origin'
import { signupLinkUrl } from '@/lib/signup-links'
import { ROUTES } from '../routes'
import { InviteList } from './invite-list'
import { legacySection } from './legacy-section'
import type { InviteRow } from './invite-table-row'
import { SignupLinkList, type SignupLinkRow, type SignupLinkState } from './signup-link-list'

export const dynamic = 'force-dynamic'

const shortDate = new Intl.DateTimeFormat('pt-BR', { dateStyle: 'short' })

export default async function InvitesPage() {
  const [rows, overview] = await Promise.all([load(), readOverview()])

  // The try/catch covers only the fetch: around the render it would swallow errors meant for the
  // error boundary.
  if (!rows) {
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

  const legacy = legacySection({
    count: rows.legacy.length,
    cutoff: overview?.legacy_cutoff ?? null,
    now: new Date(),
  })
  return (
    <>
      <SignupLinkList links={rows.links} />
      {legacy ? <InviteList invites={rows.legacy} section={legacy} /> : null}
    </>
  )
}

async function load(): Promise<{ links: SignupLinkRow[]; legacy: InviteRow[] } | null> {
  let invites: Invite[]
  try {
    invites = await listRecentInvites()
  } catch (error) {
    console.error('failed to list invites', error)
    return null
  }
  const origin = await requestOrigin()
  const now = Date.now()
  return {
    links: invites.filter((i) => i.code).map((invite) => signupRow(invite, origin, now)),
    legacy: invites.filter((i) => !i.code).map(legacyRow),
  }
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

function legacyRow(invite: Invite): InviteRow {
  return {
    id: invite.id,
    label: invite.label,
    kind: invite.kind,
    status: invite.active ? 'active' : 'revoked',
    createdAt: shortDate.format(invite.createdAt),
    deviceCount: invite.deviceCount,
    maxLeases: invite.maxLeases,
  }
}
