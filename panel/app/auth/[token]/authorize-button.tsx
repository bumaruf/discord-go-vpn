'use client'

import { Check, CircleAlert } from 'lucide-react'
import { useState, useTransition } from 'react'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { confirmLogin, type ConfirmState } from './actions'

export function AuthorizeButton({ token, signup }: { token: string; signup: boolean }) {
  const [state, setState] = useState<ConfirmState>({ done: false })
  const [pending, startTransition] = useTransition()

  if (state.done) {
    return (
      <div className="flex flex-col items-center gap-2 py-2">
        <span className="flex size-11 items-center justify-center rounded-full bg-success/12">
          <Check className="size-5 text-success" aria-hidden />
        </span>
        <p className="font-medium">{signup ? 'Conta criada' : 'Acesso autorizado'}</p>
        <p className="text-sm text-muted-foreground">Pode voltar para o app: ele já entrou.</p>
      </div>
    )
  }

  return (
    <div className="flex w-full flex-col gap-3">
      {state.error ? (
        <Alert variant="destructive" className="text-left">
          <CircleAlert />
          <AlertDescription>{state.error}</AlertDescription>
        </Alert>
      ) : null}
      <Button
        size="lg"
        className="w-full"
        disabled={pending}
        onClick={() => startTransition(async () => setState(await confirmLogin(token)))}
      >
        {pending ? 'Autorizando…' : signup ? 'Criar conta e entrar' : 'Autorizar'}
      </Button>
    </div>
  )
}
