import { ArrowLeft, ArrowRight, RotateCw } from 'lucide-react'
import { useEffect, useId, useRef, useState, type FormEvent } from 'react'
import { api, errorText, type Link, type LoginForm, type State } from '../api'
import { Button } from '../components/Button'
import { Centered } from '../components/Centered'
import { CodeInput } from '../components/CodeInput'
import { EclipseSign } from '../components/Eclipse'
import { Spinner } from '../components/Spinner'
import { TextField } from '../components/TextField'
import { useTip } from '../components/Tip'
import { toast } from '../components/toast'
import { useNow } from '../components/useNow'
import { cn } from '../components/cn'
import { isWhole } from '../codeInput'
import { sentence, showCode } from '../format'
import {
  loginCodeLength,
  digit,
  emailError,
  expiredText,
  keyInText,
  loginIntro,
  loginRequestExpiry,
  pastedLoginCode,
  requestExpired,
  resendText,
  resendWaitMs,
  sameServer,
  serverLabel,
} from '../login'

/** A code on its way to the email, and the form that asks for another. */
type Sent = { form: LoginForm; email: string; expiry: number; at: number }

/** The email, the access key when it has no account yet, then the code that arrives in it. */
export function Login({ state, roomLink }: { state: State; roomLink?: Link }) {
  const [email, setEmail] = useState('')
  const [key, setKey] = useState('')
  // The email the key was asked for: another one may have an account.
  const [keyFor, setKeyFor] = useState('')
  const [server, setServer] = useState(state.server)
  const [editServer, setEditServer] = useState(false)
  const [busy, setBusy] = useState(false)
  const [wrongEmail, setWrongEmail] = useState('')
  // What the server said, or what is wrong with the key: it goes under the last field.
  const [error, setError] = useState('')
  const [sent, setSent] = useState<Sent | null>(null)
  // The last server of a link the person decided about.
  const [answeredServer, setAnsweredServer] = useState('')
  const roomServer = roomLink?.server
  const changeServer = `Trocar o servidor: ${serverLabel(server, state.default_server)}`
  const serverTip = useTip(changeServer)
  // Anyone can write a link, and its server would get the code that opens the account.
  const unknownServer = roomLink && ![state.server, state.default_server, answeredServer].some((s) => sameServer(s, roomLink.server))
  const keyAsked = keyFor !== '' && email.trim() === keyFor
  // Counts the asks, so an answer that comes after the person went back is dropped.
  const asks = useRef(0)

  // The account of a waiting room is on that room's server.
  useEffect(() => {
    if (roomServer && sameServer(roomServer, state.default_server)) setServer(roomServer)
  }, [roomServer, state.default_server])

  async function send(form: LoginForm): Promise<boolean> {
    const askedAt = Date.now()
    const ask = ++asks.current
    setBusy(true)
    setError('')
    try {
      const started = await api.startLogin(form)
      if (ask !== asks.current) return false
      if (started.key_required) {
        setKeyFor(started.email)
        setSent(null)
        setError(started.key_problem ? sentence(started.key_problem) : '')
        return false
      }
      setSent({ form, email: started.email, expiry: loginRequestExpiry(started.expires_at, askedAt), at: askedAt })
      return true
    } catch (err) {
      if (ask === asks.current) setError(errorText(err))
      return false
    } finally {
      if (ask === asks.current) setBusy(false)
    }
  }

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (busy) return
    const wrong = emailError(email)
    // With a v1 token on this PC, asking again without a key tries it again.
    const noKey = keyAsked && !key.trim() && !state.saved_connection_token
    setWrongEmail(wrong)
    setError(!wrong && noKey ? 'Cole a chave de acesso que te mandaram.' : '')
    if (!wrong && !noKey) {
      void send({ server, email, access_key: keyAsked ? key : '' })
      return
    }
    const field = e.currentTarget.elements.namedItem(wrong ? 'email' : 'key')
    if (field instanceof HTMLElement) field.focus()
  }

  if (sent) {
    return (
      <Code
        // Each email has a code of its own, typed from nothing.
        key={sent.at}
        sent={sent}
        sending={busy}
        sendError={error}
        onType={() => setError('')}
        onResend={async () => {
          if (await send(sent.form)) toast('Enviamos outro código')
        }}
        onBack={() => {
          asks.current++
          setBusy(false)
          void api.cancelLogin()
          setSent(null)
          setError('')
        }}
      />
    )
  }

  if (unknownServer) {
    return (
      <Centered steady className="max-w-[380px] gap-5 text-center">
        <EclipseSign />
        <div className="flex flex-col items-center gap-1.5" role="alert">
          <h1 className="text-[26px] leading-8 font-semibold tracking-[-0.03em]">Link de outro servidor</h1>
          <p className="text-pretty wrap-anywhere text-muted-foreground">
            A sala <span className="font-mono text-foreground">{showCode(roomLink.code)}</span> fica em{' '}
            <b className="font-semibold text-foreground">{roomLink.server_host}</b>, que não é o servidor do Shade. Quem cuida dele
            recebe o seu e-mail e o código de entrada: só continue se você confia nessa pessoa.
          </p>
        </div>
        <div className="flex flex-wrap justify-center gap-2">
          <Button autoFocus onClick={() => setAnsweredServer(roomLink.server)}>
            Não usar esse servidor
          </Button>
          <Button variant="outline" onClick={() => {
              setAnsweredServer(roomLink.server)
              setServer(roomLink.server)
            }}>
            Confio, continuar
          </Button>
        </div>
      </Centered>
    )
  }

  return (
    <Centered steady className="max-w-[340px] gap-5">
      <EclipseSign />
      <div className="flex flex-col items-center gap-1.5 text-center">
        <h1 className="text-[26px] leading-8 font-semibold tracking-[-0.03em]">{keyAsked ? 'Criar sua conta' : 'Entrar no Shade'}</h1>
        <p className="min-h-10 text-balance text-muted-foreground" aria-live="polite">
          {loginIntro({ keyAsked, v1: state.saved_connection_token, room: roomLink && sameServer(roomLink.server, server) ? showCode(roomLink.code) : undefined })}
        </p>
      </div>
      <form onSubmit={submit} noValidate className="flex w-full flex-col gap-1.5">
        <TextField
          label="E-mail"
          name="email"
          type="email"
          autoFocus
          autoComplete="email"
          value={email}
          onChange={(e) => {
            setEmail(e.target.value)
            setWrongEmail('')
            setError('')
          }}
          error={wrongEmail || (keyAsked ? '' : error)}
        />
        {keyAsked && (
          // Room for the longest refusal, so the button stays.
          <div className="animate-enter [&_[role=alert]]:min-h-9">
            <TextField
              label="Chave de acesso"
              name="key"
              autoFocus
              autoComplete="off"
              spellCheck={false}
              value={key}
              onChange={(e) => {
                setKey(e.target.value)
                setError('')
              }}
              onPaste={(e) => {
                const found = keyInText(e.clipboardData.getData('text'))
                if (!found) return
                e.preventDefault()
                setKey(found)
                setError('')
              }}
              error={error}
              className="font-mono"
            />
          </div>
        )}
        {editServer && (
          <div className="animate-enter pb-3">
            <TextField
              label="Servidor"
              hint="Troque só se hospeda o seu."
              autoFocus
              spellCheck={false}
              placeholder={serverLabel('', state.default_server)}
              value={server}
              onChange={(e) => setServer(e.target.value)}
              className="font-mono"
            />
          </div>
        )}
        <Button type="submit" size="lg" busy={busy}>
          {busy ? <Spinner /> : <ArrowRight />}
          Continuar
        </Button>
      </form>
      <div className="flex flex-col items-center gap-1.5 text-center">
        <span className="text-[13px] leading-[18px] text-faint">
          {keyAsked ? 'Não tem uma chave? Peça a quem te chamou.' : 'É novo aqui? A chave de acesso vem em seguida.'}
        </span>
        {!editServer && (
          <button
            type="button"
            aria-label={changeServer}
            {...serverTip.on}
            onClick={() => setEditServer(true)}
            className="h-7 max-w-full press truncate rounded-lg px-2 font-mono text-xs text-faint hover:bg-surface-hover hover:text-foreground"
          >
            servidor: {serverLabel(server, state.default_server)}
            {serverTip.tip}
          </button>
        )}
      </div>
    </Centered>
  )
}

function Code({
  sent,
  sending,
  sendError,
  onType,
  onResend,
  onBack,
}: {
  sent: Sent
  sending: boolean
  /** Why another code couldn't be sent. */
  sendError: string
  onType: () => void
  onResend: () => void
  onBack: () => void
}) {
  const now = useNow()
  const [code, setCode] = useState('')
  const [checking, setChecking] = useState(false)
  const [refusal, setRefusal] = useState({ error: '', over: false })
  const statusId = useId()
  const field = useRef<HTMLInputElement>(null)
  // The person may go back while a code is checked.
  const open = useRef(true)
  useEffect(() => {
    open.current = true
    return () => {
      open.current = false
    }
  }, [])

  const expired = requestExpired(sent.expiry, now)
  const over = refusal.over || expired
  const wait = sent.at + resendWaitMs - now
  const error = sendError || refusal.error

  async function change(next: string) {
    setCode(next)
    onType()
    setRefusal({ error: '', over: false })
    if (!isWhole(next, loginCodeLength)) return
    setChecking(true)
    const answer = await api.enterCode(next).catch((err: unknown) => ({ error: errorText(err), over: false }))
    // With the right code, the app takes this screen's place.
    if (!open.current || !answer.error) return
    setChecking(false)
    setCode('')
    setRefusal({ error: sentence(answer.error), over: answer.over })
  }

  return (
    <Centered steady className="max-w-[420px] gap-5 text-center">
      <EclipseSign />
      <div className="flex flex-col items-center gap-1.5">
        <h1 className="text-[26px] leading-8 font-semibold tracking-[-0.03em]">Digite o código</h1>
        <p className="min-h-10 max-w-[340px] text-pretty wrap-anywhere text-muted-foreground">
          Mandamos 6 dígitos para <span className="text-foreground">{sent.email}</span>.
        </p>
      </div>
      <CodeInput
        ref={field}
        label="Código de 6 dígitos do e-mail"
        length={loginCodeLength}
        value={code}
        accept={digit}
        onChange={change}
        onText={(text) => {
          const pasted = pastedLoginCode(text)
          if (pasted) void change(pasted)
          else setRefusal({ error: 'Não achei um código de 6 dígitos no que você colou.', over: false })
        }}
        readOnly={checking || over}
        invalid={refusal.error !== '' || expired}
        describedBy={statusId}
        numeric
      />
      <p
        id={statusId}
        aria-live="polite"
        className={cn(
          'flex min-h-9 items-start justify-center gap-2 text-[13px] leading-[18px] text-pretty tabular-nums',
          !checking && (error || expired) ? 'text-danger' : 'text-muted-foreground',
        )}
      >
        {checking ? (
          <>
            <Spinner />
            Conferindo…
          </>
        ) : (
          error || (expired ? expiredText : 'Não chegou? Olhe também o spam.')
        )}
      </p>
      <div className="flex gap-2">
        <Button
          variant="outline"
          onClick={() => {
            field.current?.focus()
            onResend()
          }}
          busy={sending || checking || wait > 0}
          className="min-w-[168px] tabular-nums"
        >
          {sending ? <Spinner /> : <RotateCw />}
          {resendText(wait)}
        </Button>
        <Button variant="ghost" onClick={onBack}>
          <ArrowLeft />
          Trocar e-mail
        </Button>
      </div>
    </Centered>
  )
}
