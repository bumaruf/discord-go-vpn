import { ReadFailed } from '@/components/read-failed'
import { ChevronLeft } from 'lucide-react'
import Link from 'next/link'
import { notFound } from 'next/navigation'
import { accountName } from '@/lib/account-name'
import { readAudit } from '@/lib/audit'
import { readDirectory } from '@/lib/directory'
import { readInvites } from '@/lib/invites'
import { requireAdminPage } from '@/lib/require-admin'
import { parseUsagePeriod, USAGE_PERIOD_PARAM } from '@/lib/usage-period'
import { ROUTES } from '../../routes'
import { readDevicesUsage } from '../device-usage'
import { AccountDetail } from './account-detail'
import { accountHistory, accountKey } from './history'

export const dynamic = 'force-dynamic'

const HISTORY_LIMIT = 50

export default async function AccountPage({
  params,
  searchParams,
}: {
  params: Promise<{ id: string }>
  searchParams: Promise<Record<string, string | string[] | undefined>>
}) {
  const admin = await requireAdminPage()
  const { id } = await params
  const periodParam = (await searchParams)[USAGE_PERIOD_PARAM]
  const period = parseUsagePeriod(typeof periodParam === 'string' ? periodParam : undefined)

  const directory = await readDirectory()
  if (!directory) {
    return (
      <>
        <BackToAccounts />
        <ReadFailed>
          Se está conectada, a conta continua. Os dados dela voltam quando o banco responder.
        </ReadFailed>
      </>
    )
  }

  const account = directory.accounts.find((candidate) => candidate.id === id)
  if (!account) notFound()

  const devices = directory.devices.filter((device) => device.accountId === id)
  const deviceIds = devices.map((device) => device.id)
  const [entries, invites, usage] = await Promise.all([
    readAudit({ targets: [id, ...deviceIds], limit: HISTORY_LIMIT + 1 }),
    account.inviteId ? readInvites() : null,
    readDevicesUsage(deviceIds, period),
  ])
  const actors = Object.fromEntries(directory.accounts.map((a) => [a.id, accountName(a)]))
  const rooms = directory.rooms?.filter((room) => room.members.some((m) => m.account_id === id))

  return (
    <>
      <BackToAccounts />
      <AccountDetail
        directory={{ accounts: [account], devices, rooms: rooms ?? null }}
        accessKey={accountKey(account.inviteId, invites)}
        olderHistory={entries !== null && entries.length > HISTORY_LIMIT}
        history={
          entries &&
          accountHistory(entries.slice(0, HISTORY_LIMIT), { devices, actors, selfId: admin.id })
        }
        usage={usage}
        period={period}
        isSelf={id === admin.id}
      />
    </>
  )
}

function BackToAccounts() {
  return (
    <Link
      href={ROUTES.accounts.href}
      className="flex items-center gap-1 self-start rounded-md text-[13px] text-muted-foreground hover:text-foreground max-sm:-my-3 max-sm:h-11"
    >
      <ChevronLeft className="size-3.5" aria-hidden />
      {ROUTES.accounts.title}
    </Link>
  )
}
