'use client'

import { CircleAlert, Mail } from 'lucide-react'
import { useActionState, useEffect, useState } from 'react'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardFooter } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { SESSION_MAX_AGE_HOURS } from '@/lib/session-max-age'
import { finishEmailLogin, startEmailLogin, type EmailLoginStart } from './actions'

/** As the app does: the email's link is approved on another page, and this one checks. */
const POLL_MS = 2000

export function EmailLogin() {
  const [started, formAction, pending] = useActionState(startEmailLogin, null)
  const [restarted, setRestarted] = useState<EmailLoginStart | null>(null)
  const current = started === restarted ? null : started

  if (current?.ok) {
    return <WaitForEmail login={current} onRestart={() => setRestarted(started)} />
  }

  return (
    <Card>
      <CardContent>
        <form className="flex flex-col gap-4" action={formAction}>
          <div className="grid gap-2">
            <Label htmlFor="email">E-mail</Label>
            <Input
              id="email"
              name="email"
              type="email"
              autoComplete="email"
              autoFocus
              required
              disabled={pending}
              className="h-9"
            />
          </div>

          {current && !current.ok ? (
            <Alert variant="destructive">
              <CircleAlert />
              <AlertDescription>{current.error}</AlertDescription>
            </Alert>
          ) : null}

          <Button type="submit" size="lg" disabled={pending}>
            {pending ? 'Enviando…' : 'Receber link de acesso'}
          </Button>
        </form>
      </CardContent>
      <CardFooter className="justify-center text-xs text-muted-foreground">
        Sem senha: o link chega no seu e-mail. A sessão expira em {SESSION_MAX_AGE_HOURS}h.
      </CardFooter>
    </Card>
  )
}

function WaitForEmail({
  login,
  onRestart,
}: {
  login: Extract<EmailLoginStart, { ok: true }>
  onRestart: () => void
}) {
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (error) return
    // Each check waits for the previous one, so a slow server never stacks them up.
    let timer: ReturnType<typeof setTimeout>
    let stopped = false
    async function check() {
      const result = await finishEmailLogin(login.requestId, login.pollSecret)
      if (stopped) return
      if (result.state === 'failed') setError(result.error)
      else timer = setTimeout(check, POLL_MS)
    }
    timer = setTimeout(check, POLL_MS)
    return () => {
      stopped = true
      clearTimeout(timer)
    }
  }, [login, error])

  return (
    <Card>
      <CardContent className="flex flex-col items-center gap-4 text-center">
        <span className="flex size-10 items-center justify-center rounded-full bg-muted">
          <Mail className="size-5" aria-hidden />
        </span>
        <div className="flex flex-col gap-1">
          <p className="font-medium">Confira o seu e-mail</p>
          <p className="text-sm text-muted-foreground">
            Mandamos um link para <span className="text-foreground">{login.email}</span>. Clique em
            Autorizar se o código for este:
          </p>
        </div>
        <p
          className="font-mono text-4xl font-semibold tracking-[0.3em] tabular-nums"
          aria-label={`Código ${login.code.split('').join(' ')}`}
        >
          {login.code}
        </p>

        {error ? (
          <Alert variant="destructive" className="text-left">
            <CircleAlert />
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        ) : (
          <p className="animate-pulse text-xs text-muted-foreground">Esperando a autorização…</p>
        )}
      </CardContent>
      <CardFooter className="justify-center">
        <Button variant="ghost" size="sm" onClick={onRestart}>
          Usar outro e-mail
        </Button>
      </CardFooter>
    </Card>
  )
}
