import Link from 'next/link'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import type { AccountView } from '@/lib/account-view'
import { keyHref } from '../../routes'
import { setAccountRole } from '../actions'
import { formatDay } from '@/lib/dates'
import { Fact } from '@/components/ui/fact'
import { useAction } from '@/hooks/use-action'
import type { AccountKey } from './history'

export function AccountFacts({
  account,
  accessKey,
  isSelf,
}: {
  account: AccountView
  accessKey: AccountKey
  isSelf: boolean
}) {
  const { pending, run } = useAction()
  const admin = account.role === 'admin'

  return (
    <Card className="px-4">
      <dl className="grid grid-cols-2 gap-x-4 gap-y-3.5">
        <Fact label="Criada em">{formatDay(account.createdAt)}</Fact>
        <Fact label="Chave de acesso">
          <KeyLink accessKey={accessKey} />
        </Fact>
      </dl>
      <div className="flex flex-col items-start gap-2.5 border-t border-hairline pt-3.5">
        <dl>
          <Fact label="Papel">{admin ? 'Administrador' : 'Usuário'}</Fact>
        </dl>
        {isSelf ? (
          <p className="text-xs text-muted-foreground">
            Esta é a sua conta: só outro administrador muda o papel dela ou a suspende.
          </p>
        ) : (
          <Button
            variant="outline"
            disabled={pending}
            onClick={() => run(() => setAccountRole(account.id, admin ? 'user' : 'admin'))}
          >
            {admin ? 'Tirar administrador' : 'Tornar administrador'}
          </Button>
        )}
      </div>
    </Card>
  )
}

function KeyLink({ accessKey }: { accessKey: AccountKey }) {
  switch (accessKey.status) {
    case 'known':
      return (
        <Link href={keyHref(accessKey.id)} className="underline underline-offset-3">
          {accessKey.label}
        </Link>
      )
    case 'none':
      return 'Sem chave'
    case 'missing':
      return 'Não está mais em Convites'
    case 'unknown':
      return '—'
  }
}
