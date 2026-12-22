'use client'

import { Ellipsis, ShieldCheck, ShieldOff, UserRound, UserX } from 'lucide-react'
import { useTransition } from 'react'
import { useLiveState } from '@/components/live-provider'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@/components/ui/empty'
import { PageHeader } from '@/components/ui/page-header'
import { StatusDot } from '@/components/ui/status-dot'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { accountName } from '@/lib/account-name'
import type { ActionResult } from '@/lib/action-result'
import { toastResult } from '@/lib/toast-result'
import { cn } from '@/lib/utils'
import { ROUTES } from '../routes'
import { setAccountRole, suspendAccount } from './actions'

export interface AccountRow {
  id: string
  email: string
  nickname: string
  admin: boolean
  suspended: boolean
  createdAt: string
  invite: string | null
  roomsOnline: boolean
}

export function AccountList({ accounts, selfId }: { accounts: AccountRow[]; selfId: string }) {
  const { snapshot } = useLiveState()
  const [pending, startTransition] = useTransition()

  const tunnels = new Map<string, number>()
  for (const peer of snapshot.peers) {
    if (peer.account_id && peer.online) {
      tunnels.set(peer.account_id, (tunnels.get(peer.account_id) ?? 0) + 1)
    }
  }

  function run(action: () => Promise<ActionResult>) {
    startTransition(async () => toastResult(await action()))
  }

  const online = accounts.filter((a) => tunnels.has(a.id) || a.roomsOnline).length

  return (
    <>
      <PageHeader
        title={ROUTES.accounts.title}
        description={`${accounts.length} ${accounts.length === 1 ? 'conta' : 'contas'}, ${online} conectadas agora. Quem tem conta entra por e-mail em qualquer dispositivo.`}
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
                As contas nascem quando alguém se cadastra por um link de convite.
              </EmptyDescription>
            </EmptyHeader>
          </Empty>
        </Card>
      ) : (
        <Card className="py-0 [&_td]:px-4 [&_td]:py-3 [&_th]:px-4">
          <Table className="table-fixed">
            <TableHeader>
              <TableRow className="hover:bg-transparent">
                <TableHead className="h-10 text-muted-foreground">Conta</TableHead>
                <TableHead className="h-10 w-40 text-muted-foreground">Agora</TableHead>
                <TableHead className="hidden h-10 w-44 text-muted-foreground md:table-cell">
                  Link de convite
                </TableHead>
                <TableHead className="hidden h-10 w-28 text-muted-foreground sm:table-cell">
                  Desde
                </TableHead>
                <TableHead className="h-10 w-14">
                  <span className="sr-only">Ações</span>
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {accounts.map((account) => {
                const discord = tunnels.get(account.id) ?? 0
                const isSelf = account.id === selfId
                const name = accountName(account)
                return (
                  <TableRow
                    key={account.id}
                    className={cn(account.suspended && 'text-muted-foreground')}
                  >
                    <TableCell>
                      <div className="flex min-w-0 flex-col">
                        <span className="flex items-center gap-2 truncate font-medium">
                          {name}
                          {account.admin ? <Badge variant="secondary">administrador</Badge> : null}
                          {account.suspended ? <Badge variant="destructive">suspensa</Badge> : null}
                        </span>
                        <span className="truncate text-sm text-muted-foreground">
                          {account.nickname ? account.email : 'Ainda sem apelido'}
                        </span>
                      </div>
                    </TableCell>
                    <TableCell>
                      <span className="flex flex-col gap-1 text-sm">
                        <span className="flex items-center gap-2">
                          <StatusDot tone={discord > 0 ? 'online' : 'offline'} />
                          {discord > 0
                            ? `Discord em ${discord} ${discord > 1 ? 'dispositivos' : 'dispositivo'}`
                            : 'Discord desligado'}
                        </span>
                        <span className="flex items-center gap-2">
                          <StatusDot tone={account.roomsOnline ? 'online' : 'offline'} />
                          {account.roomsOnline ? 'Nas salas' : 'Fora das salas'}
                        </span>
                      </span>
                    </TableCell>
                    <TableCell className="hidden truncate text-sm text-muted-foreground md:table-cell">
                      {account.invite ?? 'Sem link (administrador)'}
                    </TableCell>
                    <TableCell className="hidden text-sm text-muted-foreground sm:table-cell">
                      {account.createdAt}
                    </TableCell>
                    <TableCell>
                      <DropdownMenu>
                        <DropdownMenuTrigger asChild>
                          <Button
                            variant="ghost"
                            size="icon"
                            disabled={pending}
                            aria-label={`Ações de ${name}`}
                          >
                            <Ellipsis />
                          </Button>
                        </DropdownMenuTrigger>
                        <DropdownMenuContent align="end">
                          {account.admin ? (
                            <DropdownMenuItem
                              disabled={isSelf}
                              onSelect={() => run(() => setAccountRole(account.id, 'user'))}
                            >
                              <ShieldOff />
                              Tirar administrador
                            </DropdownMenuItem>
                          ) : (
                            <DropdownMenuItem
                              onSelect={() => run(() => setAccountRole(account.id, 'admin'))}
                            >
                              <ShieldCheck />
                              Tornar administrador
                            </DropdownMenuItem>
                          )}
                          {account.suspended ? (
                            <DropdownMenuItem
                              onSelect={() => run(() => suspendAccount(account.id, false))}
                            >
                              <UserRound />
                              Reativar
                            </DropdownMenuItem>
                          ) : (
                            <DropdownMenuItem
                              variant="destructive"
                              disabled={isSelf}
                              onSelect={() => run(() => suspendAccount(account.id, true))}
                            >
                              <UserX />
                              Suspender agora
                            </DropdownMenuItem>
                          )}
                        </DropdownMenuContent>
                      </DropdownMenu>
                    </TableCell>
                  </TableRow>
                )
              })}
            </TableBody>
          </Table>
        </Card>
      )}
    </>
  )
}
