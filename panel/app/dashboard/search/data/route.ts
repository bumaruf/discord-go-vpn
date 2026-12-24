import { NextResponse } from 'next/server'
import { listAccounts } from '@/lib/accounts'
import { errorResponse } from '@/lib/api-response'
import { listDevices } from '@/lib/devices'
import { listRecentInvites } from '@/lib/invites'
import { deniedResponse, requireAdmin } from '@/lib/require-admin'
import { accessKeyState } from '../../invites/access-key-view'
import type { SearchIndex } from '../search-index'

export const dynamic = 'force-dynamic'

/** A route, not a Server Action: those run one at a time, and would hold back a click's own. */
export async function GET() {
  const admin = await requireAdmin()
  if (!admin.ok) return deniedResponse(admin.status)

  try {
    return NextResponse.json(await readSearchIndex(), { headers: { 'Cache-Control': 'no-store' } })
  } catch (error) {
    console.error('failed to read the search index', error)
    return errorResponse('banco indisponível', 503)
  }
}

async function readSearchIndex(): Promise<SearchIndex> {
  const [accounts, { devices }, invites] = await Promise.all([
    listAccounts(),
    listDevices(),
    listRecentInvites(),
  ])
  const now = Date.now()

  return {
    accounts: accounts.map(({ id, nickname, email, suspended, roomsOnline }) => ({
      id,
      nickname,
      email,
      suspended,
      roomsOnline,
    })),
    devices: devices.map(({ id, accountId, name, osUser, lastIp, lastSeenAt, blockedAt }) => ({
      id,
      accountId,
      name,
      osUser,
      lastIp,
      lastSeenAt,
      blockedAt,
    })),
    keys: invites.map((invite) => ({
      id: invite.id,
      label: invite.label,
      code: invite.code,
      signups: invite.signupCount,
      maxSignups: invite.maxSignups,
      state: accessKeyState(invite, now),
    })),
  }
}
