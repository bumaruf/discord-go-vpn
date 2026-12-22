'use client'

import { KeyRound } from 'lucide-react'
import { useTransition } from 'react'
import { useLiveState } from '@/components/live-provider'
import { Card } from '@/components/ui/card'
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@/components/ui/empty'
import { Table, TableBody, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import type { ActionResult } from '@/lib/action-result'
import type { Device } from '@/lib/devices'
import { toastResult } from '@/lib/toast-result'
import {
  deleteInvite,
  reactivateInvite,
  revokeInvite,
  setInviteMaxLeases,
} from '../invites/actions'
import { listedDevices } from '../peers/listed-devices'
import { NewInviteDialog } from './new-invite-dialog'
import { countOnlineByInvite, countV1Devices } from './invite-counts'
import { InviteTableRow, type InviteRow } from './invite-table-row'

/** Without `devices`, when only they didn't load, a row shows the server's own device count. */
export function InviteList({
  invites,
  devices,
  working,
}: {
  invites: InviteRow[]
  devices: Device[] | null
  /** As in `CutoffView`. */
  working: boolean
}) {
  const { snapshot } = useLiveState()
  const [pending, startTransition] = useTransition()

  const onlineByInvite = countOnlineByInvite(snapshot.peers)
  const listed = devices && listedDevices(devices, snapshot.peers)
  const active = invites.filter((invite) => invite.status === 'active')
  const revoked = invites.filter((invite) => invite.status === 'revoked')

  function run(action: () => Promise<ActionResult>) {
    startTransition(async () => toastResult(await action()))
  }

  function table(rows: InviteRow[]) {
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
            {rows.map((invite) => (
              <InviteTableRow
                key={invite.id}
                invite={invite}
                devices={
                  listed
                    ? countV1Devices(listed, invite.id)
                    : { total: invite.deviceCount, online: 0 }
                }
                dropped={onlineByInvite.get(invite.id) ?? 0}
                pending={pending}
                onRevoke={() => run(() => revokeInvite(invite.id))}
                onReactivate={working ? () => run(() => reactivateInvite(invite.id)) : undefined}
                onDelete={() => run(() => deleteInvite(invite.id))}
                onSetMaxLeases={(raw) => run(() => setInviteMaxLeases(invite.id, raw))}
              />
            ))}
          </TableBody>
        </Table>
      </Card>
    )
  }

  return (
    <div className="flex flex-col gap-8">
      <section className="flex flex-col gap-3" aria-labelledby="active-invites">
        <SectionHeading
          id="active-invites"
          title={working ? 'Ativos' : 'Vencidos'}
          note={
            working
              ? 'Cada um leva o endereço do servidor e o acesso. A pessoa cola uma vez no app antigo.'
              : 'Não dão mais acesso. Exclua os que sobraram.'
          }
          action={working ? <NewInviteDialog /> : null}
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
        <section className="flex flex-col gap-3" aria-labelledby="revoked-invites">
          <SectionHeading
            id="revoked-invites"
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
