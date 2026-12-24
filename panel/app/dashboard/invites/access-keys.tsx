'use client'

import { KeyRound, Plus } from 'lucide-react'
import { useSearchParams } from 'next/navigation'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { PageHeader } from '@/components/ui/page-header'
import { Section } from '@/components/ui/section'
import type { AccountDirectory } from '@/lib/account-view'
import { KEY_PARAM, ROUTES } from '../routes'
import { AccessKeyDrawer } from './access-key-drawer'
import { AccessKeyTable } from './access-key-table'
import type { AccessKeyRow } from './access-key-view'
import { NewAccessKeyDialog } from './new-access-key-dialog'

const NEW_PARAM = 'new'

export function AccessKeys({
  keys,
  directory,
}: {
  keys: AccessKeyRow[]
  directory: AccountDirectory | null
}) {
  const params = useSearchParams()
  const opened = keys.find((key) => key.id === params.get(KEY_PARAM))
  const active = keys.filter((key) => key.state === 'active')
  const closed = keys.filter((key) => key.state !== 'active')

  function close() {
    window.history.replaceState(null, '', ROUTES.invites.href)
  }

  const newKeyButton = (
    <Button
      onClick={() => window.history.pushState(null, '', `${ROUTES.invites.href}?${NEW_PARAM}=1`)}
    >
      <Plus aria-hidden />
      Nova chave de acesso
    </Button>
  )

  return (
    <>
      <PageHeader
        title={ROUTES.invites.title}
        description="Quem recebe uma chave cria a conta no app, com o próprio e-mail. Depois, só o e-mail basta."
        actions={keys.length > 0 ? newKeyButton : null}
      />

      {keys.length === 0 ? (
        <Card className="items-center gap-4 px-6 py-18 text-center">
          <KeyRound className="size-6 text-muted-foreground" aria-hidden />
          <div className="flex max-w-[420px] flex-col gap-1">
            <h2 className="text-base/[22px] font-semibold">Nenhuma chave de acesso ainda</h2>
            <p className="text-[13px] text-muted-foreground">
              Crie uma chave e mande para quem vai usar. Ela pode valer para uma pessoa ou para
              várias.
            </p>
          </div>
          {newKeyButton}
        </Card>
      ) : null}
      {active.length > 0 ? (
        <Section title="Ativas">
          <AccessKeyTable keys={active} active />
        </Section>
      ) : null}
      {closed.length > 0 ? (
        <Section title="Não criam mais contas">
          <AccessKeyTable keys={closed} />
        </Section>
      ) : null}

      {params.has(NEW_PARAM) ? <NewAccessKeyDialog onClose={close} /> : null}
      {opened ? (
        <AccessKeyDrawer key={opened.id} accessKey={opened} directory={directory} onClose={close} />
      ) : null}
    </>
  )
}
