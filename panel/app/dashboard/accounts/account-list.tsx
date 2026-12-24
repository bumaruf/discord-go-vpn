'use client'

import { Plus, UserRound } from 'lucide-react'
import Link from 'next/link'
import { usePathname, useSearchParams } from 'next/navigation'
import { useMemo } from 'react'
import { useLiveState } from '@/components/live-provider'
import { Avatar } from '@/components/ui/avatar'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@/components/ui/empty'
import { PageHeader } from '@/components/ui/page-header'
import { Segmented } from '@/components/ui/segmented'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import {
  accountSummary,
  accountViews,
  type AccountDirectory,
  type AccountView,
} from '@/lib/account-view'
import { cn } from '@/lib/utils'
import { accountHref, ROUTES } from '../routes'
import {
  ACCOUNT_FILTERS,
  ACCOUNT_ORDERS,
  countAccounts,
  FILTER_PARAM,
  filterAccounts,
  ORDER_PARAM,
  parseAccountFilter,
  parseAccountOrder,
  sortAccounts,
  withListParam,
  type AccountFilter,
  type AccountOrder,
} from './account-filters'
import { formatSeen } from '@/lib/dates'
import { formatUsage } from './format-usage'

const FILTER_LABELS: Record<AccountFilter, string> = {
  all: 'Todas',
  connected: 'Conectadas',
  problem: 'Com problema',
  stopped: 'Paradas há 15 dias',
}

const ORDER_LABELS: Record<AccountOrder, string> = {
  activity: 'Atividade',
  usage: 'Consumo',
  name: 'Nome',
}

const NOTHING_FILTERED: Record<AccountFilter, string> = {
  all: '',
  connected: 'Nenhuma conta conectada agora.',
  problem: 'Nenhuma conta com problema.',
  stopped: 'Nenhuma conta parada há mais de 15 dias.',
}

export function AccountList({
  directory,
  usage,
  selfId,
}: {
  directory: AccountDirectory
  /** Bytes in 30 days by account id, without the ones that used nothing. */
  usage: Record<string, number>
  selfId: string | undefined
}) {
  const { snapshot } = useLiveState()
  const pathname = usePathname()
  const params = useSearchParams()
  const filter = parseAccountFilter(params.get(FILTER_PARAM))
  const order = parseAccountOrder(params.get(ORDER_PARAM))

  const accounts = useMemo(
    () => accountViews(directory, snapshot.peers),
    [directory, snapshot.peers],
  )
  const counts = countAccounts(accounts)
  const shown = sortAccounts(filterAccounts(accounts, filter), order, usage)

  function select(key: string, value: AccountFilter | AccountOrder) {
    const query = withListParam(params, key, value)
    window.history.replaceState(null, '', query.size > 0 ? `${pathname}?${query}` : pathname)
  }

  return (
    <>
      <PageHeader
        title={ROUTES.accounts.title}
        description={`${counts.all} ${counts.all === 1 ? 'conta' : 'contas'}, ${counts.connected} ${counts.connected === 1 ? 'conectada' : 'conectadas'} agora`}
        actions={
          <Button asChild>
            <Link href={`${ROUTES.invites.href}?new=1`}>
              <Plus aria-hidden />
              Nova chave de acesso
            </Link>
          </Button>
        }
      />

      {accounts.length === 0 ? (
        <Card>
          <Empty className="py-16">
            <EmptyHeader>
              <EmptyMedia variant="icon">
                <UserRound />
              </EmptyMedia>
              <EmptyTitle>Nenhuma conta ainda</EmptyTitle>
              <EmptyDescription>
                As contas nascem quando alguém usa uma chave de acesso no app.
              </EmptyDescription>
            </EmptyHeader>
          </Empty>
        </Card>
      ) : (
        <>
          <div className="flex flex-wrap justify-between gap-3">
            <Segmented
              label="Filtro"
              value={filter}
              options={ACCOUNT_FILTERS.map((value) => ({
                value,
                label: FILTER_LABELS[value],
                count: counts[value],
              }))}
              onChange={(value) => select(FILTER_PARAM, value)}
            />
            <Segmented
              label="Ordenar por"
              value={order}
              options={ACCOUNT_ORDERS.map((value) => ({ value, label: ORDER_LABELS[value] }))}
              onChange={(value) => select(ORDER_PARAM, value)}
            />
          </div>
          {shown.length === 0 ? (
            <Card className="px-4 text-[13px] text-muted-foreground">
              {NOTHING_FILTERED[filter]}
            </Card>
          ) : (
            <AccountTable accounts={shown} usage={usage} selfId={selfId} />
          )}
        </>
      )}
    </>
  )
}

function AccountTable({
  accounts,
  usage,
  selfId,
}: {
  accounts: AccountView[]
  usage: Record<string, number>
  selfId: string | undefined
}) {
  return (
    <Table>
      <TableHeader>
        <TableRow className="hover:bg-transparent">
          <TableHead className="sm:w-[40%]">Conta</TableHead>
          <TableHead className="w-[20%] max-sm:hidden">Agora</TableHead>
          <TableHead className="w-[13%] max-sm:hidden">Dispositivos</TableHead>
          <TableHead className="w-24 sm:w-[11%]">30 dias</TableHead>
          <TableHead className="w-[16%] max-sm:hidden">Vista</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {accounts.map((account) => (
          <TableRow key={account.id} className="relative">
            <TableCell>
              <div className="flex min-w-0 items-center gap-3">
                <Avatar name={account.name} tone={account.tone} self={account.id === selfId} />
                <div className="flex min-w-0 flex-col">
                  <span className="flex min-w-0 items-center gap-2">
                    <Link
                      href={accountHref(account.id)}
                      className="truncate font-medium outline-none after:absolute after:inset-0 focus-visible:after:ring-2 focus-visible:after:ring-ring focus-visible:after:ring-inset"
                    >
                      {account.name}
                    </Link>
                    <AccountBadge account={account} />
                  </span>
                  <span className="truncate text-xs text-muted-foreground">
                    {account.nickname ? account.email : 'Ainda sem apelido'}
                  </span>
                  <span className="sr-only sm:hidden">{accountSummary(account)}</span>
                </div>
              </div>
            </TableCell>
            <TableCell
              className={cn(
                'max-sm:hidden',
                !account.connected && !account.problem && 'text-faint',
              )}
            >
              {accountSummary(account)}
            </TableCell>
            <TableCell className="tabular-nums max-sm:hidden">{account.devices.length}</TableCell>
            <TableCell className="tabular-nums">{formatUsage(usage[account.id])}</TableCell>
            <TableCell className="max-sm:hidden">
              {account.connected ? 'agora' : formatSeen(account.lastSeenAt)}
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}

function AccountBadge({ account }: { account: AccountView }) {
  if (account.problem === 'suspended') return <Badge variant="destructive">suspensa</Badge>
  if (account.problem) return <Badge variant="destructive">dispositivo bloqueado</Badge>
  return account.role === 'admin' ? <Badge variant="outline">administrador</Badge> : null
}
