'use client'

import { CircleAlert, Mail } from 'lucide-react'
import { useActionState, useState, useTransition } from 'react'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardFooter } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { SESSION_MAX_AGE_HOURS } from '@/lib/session-max-age'
import {
  finishEmailLogin,
  startEmailLogin,
  type CodeRefusal,
  type EmailLoginStart,
} from './actions'

export function EmailLogin() {
  const [started, formAction, pending] = useActionState(startEmailLogin, null)
  const [restarted, setRestarted] = useState<EmailLoginStart | null>(null)
  const current = started === restarted ? null : started

  if (current?.ok) {
    return <EnterCode login={current} onRestart={() => setRestarted(started)} />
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
              defaultValue={started?.ok ? started.email : ''}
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
            {pending ? 'Enviando…' : 'Receber código'}
          </Button>
        </form>
      </CardContent>
      <CardFooter className="justify-center text-xs text-muted-foreground">
        Sem senha: o código chega no seu e-mail. A sessão expira em {SESSION_MAX_AGE_HOURS}h.
      </CardFooter>
    </Card>
  )
}

const CODE_DIGITS = 6

function EnterCode({
  login,
  onRestart,
}: {
  login: Extract<EmailLoginStart, { ok: true }>
  onRestart: () => void
}) {
  const [code, setCode] = useState('')
  const [refusal, setRefusal] = useState<CodeRefusal | null>(null)
  const [pending, startTransition] = useTransition()

  function type(text: string) {
    const digits = text.replace(/\D/g, '').slice(0, CODE_DIGITS)
    setCode(digits)
    if (digits.length < CODE_DIGITS || pending) return
    setRefusal(null)
    startTransition(async () => {
      setRefusal(await finishEmailLogin(login.requestId, login.pollSecret, digits))
      setCode('')
    })
  }

  return (
    <Card>
      <CardContent className="flex flex-col items-center gap-4 text-center">
        <span className="flex size-10 items-center justify-center rounded-full bg-muted">
          <Mail className="size-5" aria-hidden />
        </span>
        <div className="flex flex-col gap-1">
          <p className="font-medium">Confira o seu e-mail</p>
          <p className="text-sm text-muted-foreground">
            Mandamos um código de 6 dígitos para{' '}
            <span className="text-foreground">{login.email}</span>.
          </p>
        </div>
        <Input
          aria-label="Código de 6 dígitos"
          inputMode="numeric"
          autoComplete="one-time-code"
          autoFocus
          value={code}
          onChange={(e) => type(e.target.value)}
          readOnly={pending}
          disabled={refusal?.over}
          aria-invalid={refusal !== null}
          className="h-14 max-w-56 text-center font-mono text-3xl tracking-[0.2em] tabular-nums md:text-3xl"
        />

        {refusal ? (
          <Alert variant="destructive" className="text-left">
            <CircleAlert />
            <AlertDescription>{refusal.error}</AlertDescription>
          </Alert>
        ) : (
          <p className="text-xs text-muted-foreground" aria-live="polite">
            {pending ? 'Conferindo…' : 'Vale por 10 minutos.'}
          </p>
        )}
      </CardContent>
      <CardFooter className="justify-center">
        <Button variant="ghost" size="sm" onClick={onRestart} disabled={pending}>
          {refusal?.over ? 'Pedir outro código' : 'Não chegou? Pedir outro'}
        </Button>
      </CardFooter>
    </Card>
  )
}
