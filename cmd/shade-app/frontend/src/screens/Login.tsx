import { ArrowLeft, Info, Mail, RotateCw } from 'lucide-react'
import { useEffect, useState, type FormEvent } from 'react'
import { api, errorText, on, type Link, type LoginResult, type LoginStarted, type State } from '../api'
import { Centered } from '../components/Centered'
import { Alert, BrandMark, Button, Card, ErrorText, Field, Input } from '../components/ui'
import { codeBoxes, codeLabel, countdownText, serverLabel, v1Notice } from '../login'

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
  const [server, setServer] = useState(invite?.server || state.server || '')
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

  const notice = v1Notice(state, invite !== null)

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
      className="max-w-[340px]"
      footer={
        editServer ? null : (
          <button
            type="button"
            onClick={() => setEditServer(true)}
            className="font-mono text-xs text-muted-foreground hover:text-foreground"
          >
            servidor: {serverLabel(server, state.default_server)}
          </button>
        )
      }
    >
      <div className="flex flex-col items-center gap-3 text-center">
        <BrandMark className="size-10 rounded-[10px]! [&_svg]:size-[22px]" />
        <h1 className={titleClass}>{invite ? 'Criar sua conta' : 'Entrar no Shade'}</h1>
        <p className="text-muted-foreground">
          {invite
            ? `Convite aceito${label ? ` (${label})` : ''}. Sem senha: mandamos um link de entrada para o seu e-mail.`
            : 'Sem senha: mandamos um link de entrada para o seu e-mail.'}
        </p>
      </div>
      {notice && <Alert icon={<Info className="size-4 shrink-0" />}>{notice}</Alert>}
      <Card className="w-full p-5">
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
          <Button type="submit" disabled={busy} className="h-9">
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

const titleClass = 'text-[22px] leading-7 font-semibold tracking-[-0.02em]'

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
  const now = useNow()
  return (
    <Centered className="text-center">
      <span className="inline-flex h-7 items-center gap-2 rounded-full border border-border px-2.5 text-xs text-muted-foreground">
        <Mail className="size-3.5" />
        Enviado para {started.email}
      </span>
      <div className="flex flex-col items-center gap-2">
        <h1 className={titleClass}>Abra o e-mail e toque em Autorizar</h1>
        <p className="max-w-[360px] text-muted-foreground">
          Confira se o código é o mesmo. Pode autorizar pelo celular: o app entra sozinho.
        </p>
      </div>
      <div role="img" aria-label={codeLabel(started.code)} className="flex gap-2.5">
        {codeBoxes(started.code).map((digit, i) => (
          <span
            key={i}
            aria-hidden
            className="flex h-15 w-13 items-center justify-center rounded-xl border border-border bg-background font-mono text-3xl font-medium tabular-nums"
          >
            {digit}
          </span>
        ))}
      </div>
      <p className="text-[13px] text-muted-foreground">{countdownText(started.expires_at, now)}</p>
      <div className="flex gap-2">
        <Button variant="outline" onClick={onResend} disabled={busy}>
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

function useNow(): number {
  const [now, setNow] = useState(Date.now())
  useEffect(() => {
    const id = setInterval(() => setNow(Date.now()), 1000)
    return () => clearInterval(id)
  }, [])
  return now
}
