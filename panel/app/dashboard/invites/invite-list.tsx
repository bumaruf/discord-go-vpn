'use client'

import { useTransition } from 'react'
import { useLiveState } from '@/components/live-provider'
import { Card } from '@/components/ui/card'
import { Table, TableBody, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import type { ActionResult } from '@/lib/action-result'
import { toastResult } from '@/lib/toast-result'
import { deleteInvite, reactivateInvite, revokeInvite, setInviteMaxLeases } from './actions'
import { InviteTableRow, type InviteRow } from './invite-table-row'
import type { LegacySection } from './legacy-section'
import { NewInviteDialog } from './new-invite-dialog'
import { countOnlineByInvite } from './online-by-invite'

/** The v1 invites: connection tokens, which work until the server's LEGACY_CUTOFF. */
export function InviteList({ invites, section }: { invites: InviteRow[]; section: LegacySection }) {
  const { snapshot } = useLiveState()
  const [pending, startTransition] = useTransition()

  const onlineByInvite = countOnlineByInvite(snapshot.peers)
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
              <TableHead className="h-10 text-muted-foreground">Convite</TableHead>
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
                online={onlineByInvite.get(invite.id) ?? 0}
                pending={pending}
                onRevoke={() => run(() => revokeInvite(invite.id))}
                onReactivate={
                  section.working ? () => run(() => reactivateInvite(invite.id)) : undefined
                }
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
    <section className="flex flex-col gap-4" aria-labelledby="legacy-invites">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
        <div className="flex flex-col gap-0.5">
          <h2 id="legacy-invites" className="text-lg font-medium">
            Tokens de conexão (v1)
          </h2>
          <p className="text-sm text-muted-foreground">{section.note}</p>
        </div>
        {section.working ? <NewInviteDialog /> : null}
      </div>
      <div className="flex flex-col gap-8">
        {active.length > 0 ? table(active) : null}

        {revoked.length > 0 ? (
          <section className="flex flex-col gap-3" aria-labelledby="revoked-invites">
            <div className="flex flex-col gap-0.5">
              <h3 id="revoked-invites" className="text-base font-medium">
                Revogados
              </h3>
              <p className="text-sm text-muted-foreground">
                {section.working
                  ? 'Sem acesso até serem reativados. Exclua os que não vão voltar.'
                  : 'Sem acesso. Exclua os que sobraram.'}
              </p>
            </div>
            {table(revoked)}
          </section>
        ) : null}
      </div>
    </section>
  )
}
