import type { Metadata } from 'next'
import { PublicShell } from '@/components/public/public-shell'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { appLink, DOWNLOAD_URL } from '@/lib/app-links'

export const metadata: Metadata = { title: 'Entrar numa sala do Shade', robots: { index: false } }

const ROOM_CODE = /^[A-Za-z0-9]{3}-?[A-Za-z0-9]{3}$/

/**
 * The room's name stays in the app: showing it here would tell anyone with a guessed code what
 * the room is, before they log in.
 */
export default async function RoomLinkPage({ params }: { params: Promise<{ code: string }> }) {
  const { code } = await params
  const valid = ROOM_CODE.test(code)
  const shown = valid
    ? code
        .replace('-', '')
        .toUpperCase()
        .replace(/^(.{3})/, '$1-')
    : code

  return (
    <PublicShell>
      <Card className="w-full">
        <CardContent className="flex flex-col items-center gap-5 text-center">
          {valid ? (
            <>
              <div className="flex flex-col gap-2">
                <h1 className="text-2xl font-semibold tracking-tight">Entrar numa sala</h1>
                <p className="text-sm text-muted-foreground text-balance">
                  Abra o Shade para ver a sala e entrar. O código é:
                </p>
              </div>
              <p className="w-full rounded-lg border bg-background py-3.5 font-mono text-3xl font-semibold tracking-widest">
                {shown}
              </p>
              <Button asChild size="lg" className="w-full">
                <a href={appLink('room', shown)}>Abrir no Shade</a>
              </Button>
              <p className="text-xs text-muted-foreground">
                Ainda não tem o app?{' '}
                <a
                  href={DOWNLOAD_URL}
                  className="underline underline-offset-4"
                  target="_blank"
                  rel="noreferrer"
                >
                  Baixe aqui
                </a>
                . Para entrar, você precisa de uma conta: peça um convite para o dono da sala.
              </p>
            </>
          ) : (
            <div className="flex flex-col gap-2 py-4">
              <h1 className="text-xl font-semibold">Link de sala inválido</h1>
              <p className="text-sm text-muted-foreground">Confira o link com quem te mandou.</p>
            </div>
          )}
        </CardContent>
      </Card>
    </PublicShell>
  )
}
