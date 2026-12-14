import type { Metadata } from 'next'
import { PublicShell } from '@/components/public/public-shell'
import { Card, CardContent } from '@/components/ui/card'
import { readLoginLink } from '@/lib/account-api'
import { AuthorizeButton } from './authorize-button'

export const dynamic = 'force-dynamic'

export const metadata: Metadata = { title: 'Autorizar acesso ao Go VPN', robots: { index: false } }

export default async function AuthorizePage({ params }: { params: Promise<{ token: string }> }) {
  const { token } = await params
  const link = await readLoginLink(token)

  return (
    <PublicShell>
      <Card className="w-full">
        <CardContent className="flex flex-col items-center gap-5 text-center">
          {link.ok ? (
            <>
              <div className="flex flex-col gap-2">
                <h1 className="text-2xl font-semibold tracking-tight text-balance">
                  {link.data.signup ? 'Criar a sua conta' : 'Entrar no Go VPN'}
                </h1>
                <p className="text-sm text-muted-foreground text-balance">
                  <span className="text-foreground">{link.data.email}</span> pediu acesso em{' '}
                  <span className="text-foreground">{link.data.device_name}</span>. Autorize só se o
                  código na tela for este:
                </p>
              </div>
              <p className="font-mono text-4xl font-semibold tracking-[0.3em] tabular-nums">
                {link.data.code}
              </p>
              <AuthorizeButton token={token} signup={link.data.signup} />
              <p className="text-xs text-muted-foreground">
                Não foi você? Ignore este e-mail: sem o clique, ninguém entra.
              </p>
            </>
          ) : (
            <div className="flex flex-col gap-2 py-4">
              <h1 className="text-xl font-semibold">
                {link.status === 429 ? 'Tentativas demais' : 'Esse link não vale mais'}
              </h1>
              <p className="text-sm text-muted-foreground text-balance">
                {link.status === 429
                  ? 'Espere um minuto e abra o link de novo.'
                  : link.status === 0 || link.status >= 500
                    ? 'O servidor não respondeu agora. Tente de novo em instantes.'
                    : 'Ele expira em 10 minutos e só funciona uma vez. Peça outro no app.'}
              </p>
            </div>
          )}
        </CardContent>
      </Card>
    </PublicShell>
  )
}
