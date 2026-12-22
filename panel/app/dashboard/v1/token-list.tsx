'use client'

import { KeyRound } from 'lucide-react'
import { useTransition } from 'react'
import { useLiveState } from '@/components/live-provider'
import { Card } from '@/components/ui/card'
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@/components/ui/empty'
import { Table, TableBody, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import type { ActionResult } from '@/lib/action-result'
import { toastResult } from '@/lib/toast-result'
import {
  deleteInvite,
  reactivateInvite,
  revokeInvite,
  setInviteMaxLeases,
} from '../invites/actions'
import { NewTokenDialog } from './new-token-dialog'
import { countOnlineByInvite } from './online-by-invite'
import { TokenTableRow, type TokenRow } from './token-table-row'

/** `working` is false once the server refuses v1 tokens: nothing to create or reactivate. */
export function TokenList({ tokens, working }: { tokens: TokenRow[]; working: boolean }) {
  const { snapshot } = useLiveState()
  const [pending, startTransition] = useTransition()

  const onlineByInvite = countOnlineByInvite(snapshot.peers)
  const active = tokens.filter((token) => token.status === 'active')
  const revoked = tokens.filter((token) => token.status === 'revoked')

  function run(action: () => Promise<ActionResult>) {
    startTransition(async () => toastResult(await action()))
  }

  function table(rows: TokenRow[]) {
    return (
      <Card className="py-0 [&_td]:px-4 [&_td]:py-3 [&_th]:px-4">
        {/* Fixed widths keep the active and revoked tables aligned with each other. */}
        <Table className="table-fixed">
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead className="h-10 text-muted-foreground">Token</TableHead>
              <TableHead className="h-10 w-32 text-muted-foreground sm:w-48">
                Dispositivos
              </TableHead>
              <TableHead className="hidden h-10 w-36 text-muted-foreground sm:table-cell">
                Criado em
              </TableHead>
              <TableHead className="h-10 w-14">
                <span className="sr-only">Ações</span>
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((token) => (
              <TokenTableRow
                key={token.id}
                token={token}
                online={onlineByInvite.get(token.id) ?? 0}
                pending={pending}
                onRevoke={() => run(() => revokeInvite(token.id))}
                onReactivate={working ? () => run(() => reactivateInvite(token.id)) : undefined}
                onDelete={() => run(() => deleteInvite(token.id))}
                onSetMaxLeases={(raw) => run(() => setInviteMaxLeases(token.id, raw))}
              />
            ))}
          </TableBody>
        </Table>
      </Card>
    )
  }

  return (
    <div className="flex flex-col gap-8">
      <section className="flex flex-col gap-3" aria-labelledby="active-tokens">
        <SectionHeading
          id="active-tokens"
          title={working ? 'Ativos' : 'Vencidos'}
          note={
            working
              ? 'Cada um leva o endereço do servidor e o acesso. A pessoa cola uma vez no app antigo.'
              : 'Não dão mais acesso. Exclua os que sobraram.'
          }
          action={working ? <NewTokenDialog /> : null}
        />
        {active.length > 0 ? (
          table(active)
        ) : (
          <Card>
            <Empty>
              <EmptyHeader>
                <EmptyMedia variant="icon">
                  <KeyRound />
                </EmptyMedia>
                <EmptyTitle>Nenhum token ativo</EmptyTitle>
                <EmptyDescription>Ninguém consegue entrar na versão 1 agora.</EmptyDescription>
              </EmptyHeader>
            </Empty>
          </Card>
        )}
      </section>

      {revoked.length > 0 ? (
        <section className="flex flex-col gap-3" aria-labelledby="revoked-tokens">
          <SectionHeading
            id="revoked-tokens"
            title="Revogados"
            note={
              working
                ? 'Sem acesso até serem reativados. Exclua os que não vão voltar.'
                : 'Sem acesso. Exclua os que sobraram.'
            }
          />
          {table(revoked)}
        </section>
      ) : null}
    </div>
  )
}

function SectionHeading({
  id,
  title,
  note,
  action,
}: {
  id: string
  title: string
  note: string
  action?: React.ReactNode
}) {
  return (
    <div className="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
      <div className="flex flex-col gap-0.5">
        <h2 id={id} className="text-base font-medium">
          {title}
        </h2>
        <p className="text-sm text-muted-foreground">{note}</p>
      </div>
      {action}
    </div>
  )
}
