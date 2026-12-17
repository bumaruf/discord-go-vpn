import { Download } from 'lucide-react'
import type { Metadata } from 'next'
import { PublicShell } from '@/components/public/public-shell'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { readSignupLink } from '@/lib/account-api'
import { appLink, DOWNLOAD_URL } from '@/lib/app-links'

export const dynamic = 'force-dynamic'

export const metadata: Metadata = { title: 'Convite para o Shade', robots: { index: false } }

export default async function InvitePage({ params }: { params: Promise<{ code: string }> }) {
  const { code } = await params
  const link = await readSignupLink(code)

  return (
    <PublicShell>
      <Card className="w-full">
        <CardContent className="flex flex-col items-center gap-5 text-center">
          {link.ok ? (
            <>
              <div className="flex flex-col gap-2">
                <Badge variant="secondary" className="self-center">
                  {link.data.label}
                </Badge>
                <h1 className="text-2xl font-semibold tracking-tight text-balance">
                  Você foi convidado para o Shade
                </h1>
                <p className="text-sm text-muted-foreground text-balance">
                  Discord pelo túnel e salas privadas para jogar e transmitir com o grupo.
                </p>
              </div>
              <Button asChild size="lg" className="w-full">
                <a href={appLink('invite', code)}>Abrir no Shade</a>
              </Button>
              <div className="flex w-full flex-col gap-2 border-t pt-5">
                <p className="text-sm text-muted-foreground">Ainda não tem o app?</p>
                <Button asChild variant="outline" className="w-full">
                  <a href={DOWNLOAD_URL} target="_blank" rel="noreferrer">
                    <Download aria-hidden />
                    Baixar para Windows ou Linux
                  </a>
                </Button>
                <p className="text-xs text-muted-foreground">
                  Depois de instalar, abra este link de novo: o servidor já vem configurado.
                </p>
              </div>
            </>
          ) : (
            <div className="flex flex-col gap-2 py-4">
              <h1 className="text-xl font-semibold">
                {link.status === 429 ? 'Tentativas demais' : 'Esse convite não vale mais'}
              </h1>
              <p className="text-sm text-muted-foreground text-balance">
                {link.status === 429
                  ? 'Espere um minuto e abra o link de novo.'
                  : link.status === 0 || link.status >= 500
                    ? 'O servidor não respondeu agora. Tente de novo em instantes.'
                    : 'Ele pode ter expirado, sido revogado ou já ter todas as vagas usadas. Peça um novo para quem te convidou.'}
              </p>
            </div>
          )}
        </CardContent>
      </Card>
    </PublicShell>
  )
}
