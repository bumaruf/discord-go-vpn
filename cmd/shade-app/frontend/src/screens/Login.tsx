import { ArrowLeft, Mail, RotateCw } from 'lucide-react'
import { useEffect, useState, type FormEvent } from 'react'
import { api, errorText, on, type Link, type LoginResult, type LoginStarted, type State } from '../api'
import { Centered } from '../components/Centered'
import { Button, Card, ErrorText, Field, Input } from '../components/ui'

/** Email login, or signup when an invite link opened the app. */
export function Login({
  state,
  invite,
  roomServer,
  onDropInvite,
}: {
  state: State
  invite: Link | null
  roomServer: string
  onDropInvite: () => void
}) {
  const [email, setEmail] = useState('')
  const [nickname, setNickname] = useState('')
  const [server, setServer] = useState(invite?.server || roomServer || state.server || '')
  const [editServer, setEditServer] = useState(false)
  const [label, setLabel] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [started, setStarted] = useState<LoginStarted | null>(null)

  useEffect(() => {
    if (roomServer) setServer(roomServer)
  }, [roomServer])

  useEffect(() => {
    if (invite?.server) setServer(invite.server)
    setLabel('')
    if (!invite) return
    api
      .signupLink(invite.server ?? '', invite.code)
      .then((l) => setLabel(l.label))
      .catch((err: unknown) => setError(errorText(err)))
  }, [invite])

  useEffect(
    () =>
      on<LoginResult>('login', (res) => {
        if (res.error) {
          setStarted(null)
          setError(res.error)
        }
      }),
    [],
  )

  async function send(e?: FormEvent) {
    e?.preventDefault()
    setBusy(true)
    setError('')
    try {
      setStarted(
        await api.startLogin({
          server,
          email,
          invite_code: invite?.code ?? '',
          nickname: invite ? nickname : '',
        }),
      )
    } catch (err) {
      setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }

  const shownServer = server || state.default_server

  if (started) {
    return (
      <Waiting
        started={started}
        busy={busy}
        onResend={() => send()}
        onBack={() => {
          api.cancelLogin()
          setStarted(null)
        }}
      />
    )
  }

  return (
    <Centered
      footer={
        editServer ? null : (
          <button type="button" onClick={() => setEditServer(true)} className="hover:text-foreground">
            servidor: {shownServer}
          </button>
        )
      }
    >
      <div className="flex flex-col items-center gap-2 text-center">
        <h1 className="text-2xl font-semibold tracking-tight">{invite ? 'Criar sua conta' : 'Entrar'}</h1>
        <p className="max-w-[340px] text-muted-foreground">
          {invite
            ? `Convite aceito${label ? ` (${label})` : ''}. Sem senha: mandamos um link de entrada para o seu e-mail.`
            : 'Sem senha: mandamos um link de entrada para o seu e-mail.'}
        </p>
      </div>
      <Card className="w-full p-6">
        <form onSubmit={send} className="flex flex-col gap-4">
          <Field label="E-mail">
            <Input
              type="email"
              required
              autoFocus
              autoComplete="email"
              placeholder="voce@exemplo.com"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
            />
          </Field>
          {invite && (
            <Field label="Apelido nas salas" hint="Como os outros te veem.">
              <Input required maxLength={32} value={nickname} onChange={(e) => setNickname(e.target.value)} />
            </Field>
          )}
          {editServer && (
            <Field label="Servidor" hint="Vem do convite; troque só se hospeda o seu.">
              <Input placeholder={state.default_server} value={server} onChange={(e) => setServer(e.target.value)} />
            </Field>
          )}
          <ErrorText>{error}</ErrorText>
          <Button variant="primary" type="submit" disabled={busy} className="h-10">
            <Mail />
            Enviar link de entrada
          </Button>
        </form>
      </Card>
      <p className="text-[13px] text-muted-foreground">
        {invite ? (
          <button type="button" onClick={onDropInvite} className="hover:text-foreground">
            Já tem conta? Só o e-mail basta, em qualquer PC.
          </button>
        ) : (
          'Conta nova só por link de convite.'
        )}
      </p>
    </Centered>
  )
}

function Waiting({
  started,
  busy,
  onResend,
  onBack,
}: {
  started: LoginStarted
  busy: boolean
  onResend: () => void
  onBack: () => void
}) {
  const left = useCountdown(started.expires_at)
  return (
    <Centered>
      <span className="inline-flex items-center gap-2 rounded-full border border-border px-3 py-1 text-xs text-muted-foreground">
        <Mail className="size-3.5" />
        Enviado para {started.email}
      </span>
      <div className="flex flex-col items-center gap-2 text-center">
        <h1 className="text-2xl font-semibold tracking-tight">Abra o e-mail e toque em Autorizar</h1>
        <p className="max-w-[360px] text-muted-foreground">
          Confira se o código é o mesmo. Pode autorizar pelo celular: o app entra sozinho.
        </p>
      </div>
      <div className="flex gap-3" aria-label={`Código ${started.code}`}>
        {started.code.split('').map((digit, i) => (
          <span
            key={i}
            className="flex h-16 w-14 items-center justify-center rounded-xl border border-border bg-card font-mono text-3xl font-medium animate-gv-rise"
            style={{ animationDelay: `${i * 80}ms` }}
          >
            {digit}
          </span>
        ))}
      </div>
      <p className="text-[13px] text-muted-foreground">
        {left > 0 ? `Esperando a confirmação · expira em ${clock(left)}` : 'O pedido expirou: peça um novo.'}
      </p>
      <div className="flex gap-2">
        <Button onClick={onResend} disabled={busy}>
          <RotateCw />
          Reenviar
        </Button>
        <Button variant="ghost" onClick={onBack}>
          <ArrowLeft />
          Trocar e-mail
        </Button>
      </div>
    </Centered>
  )
}

function useCountdown(until: string): number {
  const [now, setNow] = useState(Date.now())
  useEffect(() => {
    const id = setInterval(() => setNow(Date.now()), 1000)
    return () => clearInterval(id)
  }, [])
  return Math.max(0, Math.floor((Date.parse(until) - now) / 1000))
}

function clock(seconds: number): string {
  return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`
}
