import 'server-only'

import { actOnProvisiond, readProvisiond } from './provisiond'

/** GET /admin/accounts (testdata/contracts/admin-accounts.json). */
export interface AccountsResponse {
  accounts: {
    id: string
    email: string
    nickname: string
    role: string
    status: string
    invite_id?: string
    created_at: string
    rooms_online: boolean
  }[]
}

export type AccountRole = 'user' | 'admin'

export interface Account {
  id: string
  email: string
  /** Empty until the person chooses one in the app. */
  nickname: string
  role: AccountRole
  suspended: boolean
  inviteId: string | null
  createdAt: Date
  roomsOnline: boolean
}

/** Newest first. */
export async function listAccounts(): Promise<Account[]> {
  const { accounts } = await readProvisiond<AccountsResponse>('/admin/accounts')
  return accounts.map((a) => ({
    id: a.id,
    email: a.email,
    nickname: a.nickname,
    role: a.role === 'admin' ? 'admin' : 'user',
    suspended: a.status === 'suspended',
    inviteId: a.invite_id ?? null,
    createdAt: new Date(a.created_at),
    roomsOnline: a.rooms_online,
  }))
}

function accountPath(accountId: string, action: string): string {
  return `/admin/accounts/${encodeURIComponent(accountId)}/${action}`
}

/** Suspending drops the account's sessions, tunnels and room connection at once. */
export function setAccountSuspended(accountId: string, suspended: boolean) {
  return actOnProvisiond('POST', accountPath(accountId, suspended ? 'suspend' : 'activate'))
}

export function setAccountRole(accountId: string, role: AccountRole) {
  return actOnProvisiond('PUT', accountPath(accountId, 'role'), { role })
}
