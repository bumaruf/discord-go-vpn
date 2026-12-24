'use client'

import { Ban, RotateCcw, Trash2, XIcon } from 'lucide-react'
import Link from 'next/link'
import { useState, useTransition } from 'react'
import { useLiveState } from '@/components/live-provider'
import { Avatar } from '@/components/ui/avatar'
import { Button } from '@/components/ui/button'
import { InlineConfirm } from '@/components/ui/inline-confirm'
import { Sheet, SheetClose, SheetContent, SheetTitle } from '@/components/ui/sheet'
import { accountSummary, accountViews, type AccountDirectory } from '@/lib/account-view'
import { toastResult } from '@/lib/toast-result'
import { accountHref } from '../routes'
import { accessKeyDeletionText } from './access-key-texts'
import { ACCESS_KEY_STATE_LABEL, peopleText, type AccessKeyRow } from './access-key-view'
import { deleteInvite, reactivateInvite, revokeInvite } from './actions'
import { CopyMessageButton } from './copy-button'
import { dayMonth } from '@/lib/dates'

export function AccessKeyDrawer({
  accessKey,
  directory,
  onClose,
}: {
  accessKey: AccessKeyRow
  directory: AccountDirectory | null
  onClose: () => void
}) {
  const [pending, startTransition] = useTransition()
  const [deletion, setDeletion] = useState<'idle' | 'asking' | 'canceled'>('idle')
  const revoked = accessKey.state === 'revoked'
  const { title, description } = accessKeyDeletionText(accessKey)

  function toggle() {
    startTransition(async () => {
      toastResult(await (revoked ? reactivateInvite(accessKey.id) : revokeInvite(accessKey.id)))
    })
  }

  function remove() {
    startTransition(async () => {
      const result = await deleteInvite(accessKey.id, accessKey.label)
      toastResult(result)
      if (result.ok) onClose()
    })
  }

  return (
    <Sheet
      open
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <SheetContent className="gap-0" showCloseButton={false} aria-describedby={undefined}>
        <div className="flex items-center justify-between gap-3 border-b border-hairline py-4 pr-4 pl-5">
          <SheetTitle className="truncate font-semibold">{accessKey.label}</SheetTitle>
          <SheetClose asChild>
            <Button variant="ghost" size="icon" aria-label="Fechar">
              <XIcon />
            </Button>
          </SheetClose>
        </div>

        <div className="flex min-h-0 grow flex-col gap-5 overflow-y-auto p-5">
          <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2.5">
            <span className="font-mono text-base select-all">{accessKey.code}</span>
            {accessKey.state === 'active' ? (
              <CopyMessageButton accessKey={accessKey} variant="default" />
            ) : null}
          </div>

          <dl className="grid grid-cols-2 gap-x-4 gap-y-3.5">
            <Fact term="Pessoas">{peopleText(accessKey)}</Fact>
            <Fact term="Validade">{accessKey.expires}</Fact>
            <Fact term="Criada em">{accessKey.created}</Fact>
            <Fact term="Estado">{ACCESS_KEY_STATE_LABEL[accessKey.state]}</Fact>
          </dl>

          <div className="flex flex-col gap-2">
            <h3 className="text-[13px] font-medium text-muted-foreground">
              Contas criadas com ela
            </h3>
            {directory ? (
              <CreatedAccounts inviteId={accessKey.id} directory={directory} />
            ) : (
              <p className="text-[13px]">
                Não consegui ler as contas. Recarregue a página para tentar de novo.
              </p>
            )}
          </div>

          {deletion === 'asking' ? (
            <InlineConfirm
              title={title}
              confirmLabel="Excluir chave"
              pending={pending}
              onConfirm={remove}
              onCancel={() => setDeletion('canceled')}
            >
              {description}
            </InlineConfirm>
          ) : null}
        </div>

        {deletion === 'asking' ? null : (
          <div className="flex flex-wrap items-center justify-end gap-2 border-t border-hairline px-5 py-3.5">
            <p className="flex-[1_1_180px] text-xs text-muted-foreground">
              {revoked
                ? 'Quem já criou a conta com ela continua entrando.'
                : 'Revogar só impede contas novas, e dá para reativar.'}
            </p>
            <Button
              variant="ghost"
              // The confirmation took the focus from here, so canceling gives it back.
              autoFocus={deletion === 'canceled'}
              disabled={pending}
              onClick={() => setDeletion('asking')}
            >
              <Trash2 aria-hidden />
              Excluir
            </Button>
            <Button
              variant={revoked ? 'outline' : 'destructive'}
              disabled={pending}
              onClick={toggle}
            >
              {revoked ? <RotateCcw aria-hidden /> : <Ban aria-hidden />}
              {revoked ? 'Reativar' : 'Revogar'}
            </Button>
          </div>
        )}
      </SheetContent>
    </Sheet>
  )
}

function Fact({ term, children }: { term: string; children: string }) {
  return (
    <div>
      <dt className="mb-0.5 text-xs text-muted-foreground">{term}</dt>
      <dd className="text-[13px]/[18px] tabular-nums">{children}</dd>
    </div>
  )
}

function CreatedAccounts({
  inviteId,
  directory,
}: {
  inviteId: string
  directory: AccountDirectory
}) {
  const { snapshot } = useLiveState()
  const accounts = accountViews(directory, snapshot.peers).filter(
    (account) => account.inviteId === inviteId,
  )

  if (accounts.length === 0) {
    return <p className="text-[13px]">Ninguém criou conta com ela ainda.</p>
  }

  return (
    <ul>
      {accounts.map((account) => (
        <li key={account.id} className="border-t border-hairline">
          <Link
            href={accountHref(account.id)}
            className="group/account flex min-h-11 items-center gap-3 rounded-sm text-sm outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            <Avatar name={account.name} tone={account.tone} />
            <span className="min-w-0 grow truncate font-medium group-hover/account:underline">
              {account.name}
              <span className="sr-only">, {accountSummary(account)}</span>
            </span>
            <span className="text-xs text-muted-foreground tabular-nums">
              {dayMonth.format(account.createdAt)}
            </span>
          </Link>
        </li>
      ))}
    </ul>
  )
}
