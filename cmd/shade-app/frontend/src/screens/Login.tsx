import { ArrowLeft, Mail, RotateCw } from 'lucide-react'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { api, errorText, on, type Link, type LoginResult, type LoginStarted, type State } from '../api'
import { Button } from '../components/Button'
import { Centered } from '../components/Centered'
import { CodeBoxes } from '../components/CodeBoxes'
import { EclipseSign } from '../components/Eclipse'
import { Notice } from '../components/Notice'
import { Spinner } from '../components/Spinner'
import { TextField } from '../components/TextField'
import { toast } from '../components/toast'
import { useNow } from '../components/useNow'
import { cn } from '../components/cn'
import { countdownText, emailError, loginIntro, nicknameError, requestExpired, serverLabel, v1Notice } from '../login'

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
  const [server, setServer] = useState(state.server)
  const [editServer, setEditServer] = useState(false)
  // The invite's name, once the server accepted it.
  const [accepted, setAccepted] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [wrong, setWrong] = useState({ email: '', nickname: '' })
  // What the server refused, which no field of the form answers for.
  const [error, setError] = useState('')
  const [started, setStarted] = useState<LoginStarted | null>(null)

  useEffect(() => {
    if (roomServer) setServer(roomServer)
  }, [roomServer])

  useEffect(() => {
    setAccepted(null)
    setWrong({ email: '', nickname: '' })
    setError('')
    if (!invite) return
    // An invite link names its server unless it is the default one.
    setServer(invite.server ?? '')
    let current = true
    api
      .signupLink(invite.server ?? '', invite.code)
      .then((link) => current && setAccepted(link.label))
      .catch((err: unknown) => current && setError(errorText(err)))
    return () => {
      current = false
    }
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

  async function send(): Promise<boolean> {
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
      return true
    } catch (err) {
      setError(errorText(err))
      return false
    } finally {
      setBusy(false)
    }
  }

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const found = { email: emailError(email), nickname: invite ? nicknameError(nickname) : '' }
    setWrong(found)
    if (!found.email && !found.nickname) {
      send()
      return
    }
    setError('')
    const field = e.currentTarget.elements.namedItem(found.email ? 'email' : 'nickname')
    if (field instanceof HTMLElement) field.focus()
  }

  if (started) {
    return (
      <Waiting
        started={started}
        busy={busy}
        error={error}
        onResend={async () => {
          if (await send()) toast('Enviamos outro e-mail')
        }}
        onBack={() => {
          api.cancelLogin()
          setStarted(null)
          setError('')
        }}
      />
    )
  }

  const notice = v1Notice(state, invite !== null)
  const serverName = serverLabel(server, state.default_server)

  return (
    <Centered className="max-w-[340px] gap-5">
      <EclipseSign />
      <div className="flex flex-col items-center gap-1.5 text-center">
        <h1 className="text-[26px] leading-8 font-semibold tracking-[-0.03em]">
          {invite ? 'Criar sua conta' : 'Entrar no Shade'}
        </h1>
        <p className="text-pretty text-muted-foreground">{loginIntro(accepted)}</p>
      </div>
      {notice && (
        <Notice tone="warning" title={notice.title}>
          {notice.text}
        </Notice>
      )}
      <form onSubmit={submit} noValidate className="flex w-full flex-col gap-2">
        <TextField
          label="E-mail"
          name="email"
          type="email"
          autoFocus
          autoComplete="email"
          placeholder="voce@exemplo.com"
          value={email}
          onChange={(e) => {
            setEmail(e.target.value)
            setWrong((w) => ({ ...w, email: '' }))
          }}
          // The server's refusal takes the place of the line kept for this one.
          error={error ? undefined : wrong.email}
        />
        {invite && (
          <div className="pb-2">
            <TextField
              label="Apelido nas salas"
              name="nickname"
              hint={wrong.nickname ? undefined : 'Como os outros te veem nas salas.'}
              autoComplete="nickname"
              maxLength={24}
              value={nickname}
              onChange={(e) => {
                setNickname(e.target.value)
                setWrong((w) => ({ ...w, nickname: '' }))
              }}
              error={wrong.nickname || undefined}
            />
          </div>
        )}
        {editServer && (
          <div className="animate-enter pb-2">
            <TextField
              label="Servidor"
              hint="Vem do convite; troque só se hospeda o seu."
              autoFocus
              spellCheck={false}
              placeholder={serverLabel('', state.default_server)}
              value={server}
              onChange={(e) => setServer(e.target.value)}
              className="font-mono"
            />
          </div>
        )}
        <Refusal>{error}</Refusal>
        <Button type="submit" size="lg" disabled={busy}>
          {busy ? <Spinner /> : <Mail />}
          Enviar link de entrada
        </Button>
      </form>
      <div className="flex flex-col items-center gap-1.5">
        {invite ? (
          <button type="button" onClick={onDropInvite} className={cn(quiet, 'h-8 px-2.5 text-[13px]')}>
            Já tem conta? Só o e-mail basta, em qualquer PC.
          </button>
        ) : (
          <span className="text-[13px] leading-[18px] text-faint">Conta nova só por link de convite.</span>
        )}
        {!editServer && (
          <button
            type="button"
            title="Trocar o servidor"
            onClick={() => setEditServer(true)}
            className={cn(quiet, 'h-7 max-w-full truncate px-2 font-mono text-xs')}
          >
            servidor: {serverName}
          </button>
        )}
      </div>
    </Centered>
  )
}

const quiet = 'press rounded-lg text-faint hover:bg-surface-hover hover:text-foreground'

/** What the server answered, as the Go side translated it, in the form's own voice. */
function Refusal({ children }: { children: string }) {
  if (!children) return null
  return (
    <p role="alert" className="text-[13px] leading-[18px] text-pretty text-danger first-letter:uppercase">
      {children}
    </p>
  )
}

function Waiting({
  started,
  busy,
  error,
  onResend,
  onBack,
}: {
  started: LoginStarted
  busy: boolean
  error: string
  onResend: () => void
  onBack: () => void
}) {
  const now = useNow()
  const expired = requestExpired(started.expires_at, now)
  const title = useRef<HTMLHeadingElement>(null)
  // The form that had the focus is gone: a screen reader goes on from here.
  useEffect(() => title.current?.focus(), [])

  return (
    <Centered className="max-w-[420px] gap-[22px] text-center">
      <span className="flex h-[30px] max-w-full items-center gap-2 rounded-full border border-line bg-surface-inset px-3 text-xs text-muted-foreground [&>svg]:size-3.5 [&>svg]:shrink-0">
        <Mail />
        <span className="truncate">Enviado para {started.email}</span>
      </span>
      <div className="flex flex-col items-center gap-2">
        <h1
          ref={title}
          tabIndex={-1}
          className="text-2xl leading-[30px] font-semibold tracking-[-0.025em] outline-none"
        >
          Abra o e-mail e toque em Autorizar
        </h1>
        <p className="max-w-[360px] text-pretty text-muted-foreground">
          Confira se o código é o mesmo. Pode autorizar pelo celular: o app entra sozinho.
        </p>
      </div>
      <CodeBoxes code={started.code} />
      <p
        role={expired ? 'alert' : undefined}
        className={cn(
          'flex items-center gap-2 text-[13px] leading-[18px] tabular-nums',
          expired ? 'text-danger' : 'text-muted-foreground',
        )}
      >
        {!expired && <Spinner />}
        {countdownText(started.expires_at, now)}
      </p>
      <Refusal>{error}</Refusal>
      <div className="flex gap-2">
        <Button variant="outline" onClick={onResend} disabled={busy}>
          {busy ? <Spinner /> : <RotateCw />}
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
