'use client'

import { type ReactNode, useActionState, useState, useTransition } from 'react'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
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
    <LoginCard>
      <form className="flex flex-col gap-4" action={formAction}>
        <div className="grid gap-1.5">
          <Label htmlFor="email" className="text-[13px] font-normal text-muted-foreground">
            E-mail
          </Label>
          <Input
            id="email"
            name="email"
            type="email"
            placeholder="voce@exemplo.com"
            autoComplete="email"
            defaultValue={started?.ok ? started.email : ''}
            autoFocus
            required
            disabled={pending}
            className="h-11"
          />
        </div>

        {current && !current.ok ? <LoginError>{current.error}</LoginError> : null}

        <Button type="submit" size="lg" className="text-[13px]" disabled={pending}>
          {pending ? 'Enviando…' : 'Receber código'}
        </Button>
      </form>
      <p className="text-center text-xs text-muted-foreground">
        Sem senha: o código chega no seu e-mail. A sessão expira em {SESSION_MAX_AGE_HOURS}h.
      </p>
    </LoginCard>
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
    <LoginCard>
      <div className="flex flex-col gap-1 text-center">
        <h2 className="text-base leading-[22px] font-semibold">Confira o seu e-mail</h2>
        <p className="text-[13px] leading-[18px] text-muted-foreground">
          Mandamos um código de 6 dígitos para{' '}
          <span className="break-words text-foreground">{login.email}</span>.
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
        className="h-14 w-56 self-center text-center font-mono text-[28px] tracking-[0.2em] tabular-nums not-focus-visible:aria-invalid:ring-0 disabled:opacity-100 md:text-[28px] dark:disabled:bg-background"
      />

      {refusal ? (
        <LoginError>{refusal.error}</LoginError>
      ) : (
        <p className="text-center text-xs text-muted-foreground" aria-live="polite">
          {pending ? 'Conferindo…' : 'Vale por 10 minutos.'}
        </p>
      )}

      <Button variant={refusal?.over ? 'outline' : 'ghost'} onClick={onRestart} disabled={pending}>
        {refusal?.over ? 'Pedir outro código' : 'Não chegou? Pedir outro'}
      </Button>
    </LoginCard>
  )
}

function LoginCard({ children }: { children: ReactNode }) {
  return (
    <Card className="[--card-spacing:--spacing(6)]">
      <CardContent className="flex flex-col gap-4">{children}</CardContent>
    </Card>
  )
}

function LoginError({ children }: { children: string }) {
  return (
    <p role="alert" className="text-center text-[13px] leading-[18px] text-danger">
      {children}
    </p>
  )
}
