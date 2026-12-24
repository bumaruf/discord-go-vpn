import Link from 'next/link'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { ROUTES } from '../../routes'

export default function AccountNotFound() {
  return (
    <Card className="items-center gap-4 px-6 py-18 text-center">
      <div className="flex flex-col gap-1">
        <h1 className="text-base/[22px] font-semibold">Essa conta não existe</h1>
        <p className="text-[13px] text-muted-foreground">
          O link pode estar incompleto, ou a conta foi apagada do servidor.
        </p>
      </div>
      <Button asChild variant="outline">
        <Link href={ROUTES.accounts.href}>Ver todas as contas</Link>
      </Button>
    </Card>
  )
}
