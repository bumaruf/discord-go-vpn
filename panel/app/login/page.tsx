import { redirect } from 'next/navigation'
import { auth } from '@/auth'
import { BrandMark } from '@/components/ui/brand-mark'
import { serverName } from '@/lib/env'
import { EmailLogin } from './email-login'

export default async function LoginPage() {
  const session = await auth()
  if (session?.user) redirect('/dashboard')

  return (
    <main className="flex justify-center px-4 py-24 sm:px-6">
      <div className="flex w-full max-w-sm flex-col gap-6">
        <div className="flex flex-col items-center gap-4 text-center">
          <BrandMark className="size-[38px] rounded-[11px] [&_svg]:size-[21px]" />
          <div className="flex flex-col gap-1">
            <h1 className="text-2xl font-semibold tracking-tight">Entrar no painel</h1>
            <p className="text-sm text-muted-foreground">
              Para contas de administrador do servidor{' '}
              <span className="font-mono text-foreground">{serverName()}</span>
            </p>
          </div>
        </div>

        <EmailLogin />
      </div>
    </main>
  )
}
