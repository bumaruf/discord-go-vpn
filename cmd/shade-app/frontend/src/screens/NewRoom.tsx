import { Info } from 'lucide-react'
import { useEffect, useId, useRef, useState, type FormEvent } from 'react'
import { api, errorReason, errorText, type Link, type Room, type State } from '../api'
import { Avatar } from '../components/Avatar'
import { Button } from '../components/Button'
import { cn } from '../components/cn'
import { CodeInput } from '../components/CodeInput'
import { Limits, serverDefaultLimit } from '../components/Limits'
import { Modal } from '../components/Modal'
import { Spinner } from '../components/Spinner'
import { useNickname } from '../components/NicknameField'
import { TextField } from '../components/TextField'
import { toast } from '../components/toast'
import { cleanCode, showCode } from '../format'
import { codeChar, roomCodeLength, codeStatus, foreignLink, pastedCode, wholeCode, type CodeStatus, type Lookup } from '../joinRoom'
import { invitationText } from '../rooms'

type Dialog = {
  state: State
  /** The person is in the room, created, joined or already in it; the rooms open on it. */
  onEntered: (room: Room) => void
  onClose: () => void
}

/** The window over the rooms that creates one, or joins one by its code or link. */
export function NewRoom({
  initial: { mode, link },
  rooms,
  ...dialog
}: Dialog & { initial: { mode: 'create' | 'join'; link?: Link }; rooms: Room[] | null }) {
  if (mode === 'join' && link && foreignLink(link, dialog.state.server)) return <Foreign link={link} {...dialog} />
  if (!dialog.state.account.nickname) return <Nickname {...dialog} />
  if (mode === 'create') return <Create {...dialog} />
  return <Join link={link} rooms={rooms} {...dialog} />
}

/** Whether the window is still open, for an answer that comes after the person moved on. */
function useStillOpen() {
  const open = useRef(true)
  useEffect(() => {
    open.current = true
    return () => {
      open.current = false
    }
  }, [])
  return open
}

/** Stands before both for an account without a nickname, which the server lets into no room; having one brings them. */
function Nickname({ state, onClose }: Dialog) {
  const { saving, save, field } = useNickname(state)
  return (
    <Modal
      title="Como quer ser chamado?"
      description="Para criar uma sala ou entrar em uma, escolha o nome que os outros vão ver."
      onClose={onClose}
      onSubmit={save}
      actions={
        <>
          <Button variant="ghost" className="px-3.5" onClick={onClose}>
            Cancelar
          </Button>
          <Button type="submit" busy={saving}>
            Continuar
          </Button>
        </>
      }
    >
      <TextField {...field} autoFocus />
    </Modal>
  )
}

function Create({ state, onEntered, onClose }: Dialog) {
  const [name, setName] = useState('')
  const [max, setMax] = useState(serverDefaultLimit)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const stillOpen = useStillOpen()

  async function submit(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      const room = await api.createRoom(name.trim(), max)
      const copied = await api.copyText(invitationText(room, state.pages)).catch(() => false)
      toast(copied ? 'Sala criada, convite copiado' : 'Sala criada')
      if (stillOpen.current) onEntered(room)
    } catch (err) {
      setError(errorText(err))
      setBusy(false)
    }
  }

  return (
    <Modal
      title="Criar sala"
      description="Você vira o dono. O convite já vai para a área de transferência."
      onClose={onClose}
      onSubmit={submit}
      actions={
        <>
          <Button variant="ghost" className="px-3.5" onClick={onClose}>
            Cancelar
          </Button>
          <Button type="submit" busy={busy} disabled={!name.trim()}>
            Criar e copiar convite
          </Button>
        </>
      }
    >
      <TextField
        label="Nome da sala"
        autoFocus
        autoComplete="off"
        maxLength={40}
        placeholder="Sexta do Valheim"
        value={name}
        onChange={(e) => setName(e.target.value)}
      />
      <div className="flex flex-col gap-1.5">
        <Limits value={max} onChange={setMax} offerServerDefault />
        <span className="text-xs leading-4 text-faint">Padrão é o que o servidor definir. Dá para mudar depois.</span>
      </div>
      <AddressNotice />
      <Failure>{error}</Failure>
    </Modal>
  )
}

/** Between two characters corrected in a whole code, which would each be asked about. */
const correctingMs = 400

function Join({ rooms, link, onEntered, onClose }: Dialog & { link?: Link; rooms: Room[] | null }) {
  const linked = cleanCode(link?.code ?? '')
  const [code, setCode] = useState(linked)
  const [lookup, setLookup] = useState<Lookup>(null)
  const [attempt, setAttempt] = useState(0)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const field = useRef<HTMLInputElement>(null)
  const statusId = useId()
  const mine = rooms?.find((r) => cleanCode(r.code) === code)
  const known = mine !== undefined
  const stillOpen = useStillOpen()

  // A pasted link comes back as another link, maybe to the same code, over what was typed since.
  const [shownLink, setShownLink] = useState(link)
  if (link !== shownLink) {
    setShownLink(link)
    setCode(linked)
    setBusy(false)
  }
  const latestLink = useRef(link)
  const correcting = useRef(false)
  useEffect(() => {
    latestLink.current = link
  }, [link])

  useEffect(() => {
    setError('')
    if (!wholeCode(code) || known) {
      setLookup(null)
      return
    }
    setLookup('looking')
    let alive = true
    const ask = () =>
      api
        .previewRoom(showCode(code))
        .then((preview) => alive && setLookup({ preview }))
        .catch((err: unknown) => alive && setLookup({ error: errorReason(err) }))
    const timer = correcting.current ? setTimeout(ask, correctingMs) : (ask(), undefined)
    correcting.current = false
    return () => {
      alive = false
      clearTimeout(timer)
    }
  }, [code, known, attempt])

  function type(next: string) {
    correcting.current = wholeCode(code) && wholeCode(next)
    setError('')
    setCode(next)
  }

  /** A whole code or a link takes the place of what is there. */
  function paste(text: string) {
    setError('')
    if (!text.includes('://')) {
      const pasted = pastedCode(text)
      if (pasted) setCode(pasted)
      else setError('Não achei um código de sala no que você colou.')
      return
    }
    api
      .openLink(text)
      .then((ok) => !ok && setError('Esse link não é de uma sala. Cole o código ou o link da sala.'))
      .catch((err: unknown) => setError(errorText(err)))
  }

  function lookAgain() {
    // The button goes away with the error.
    field.current?.focus()
    setAttempt((n) => n + 1)
  }

  async function join(e: FormEvent) {
    e.preventDefault()
    if (mine) return onEntered(mine)
    setBusy(true)
    setError('')
    // Another link may take this one's place meanwhile.
    const current = () => stillOpen.current && latestLink.current === link
    try {
      const room = await api.joinRoom(showCode(code))
      toast(`Você entrou em ${room.name}`)
      if (current()) onEntered(room)
    } catch (err) {
      if (!current()) return
      setError(errorText(err))
      setBusy(false)
    }
  }

  const status = codeStatus(lookup, mine)
  const refused = status.kind === 'missing' || status.kind === 'full' || error !== ''

  return (
    <Modal
      title="Entrar com código"
      description="Digite o código, ou cole ele ou o link da sala."
      onClose={onClose}
      onSubmit={join}
      actions={
        <Button type="submit" busy={busy} disabled={status.kind !== 'found' && !mine}>
          {mine ? 'Abrir a sala' : 'Entrar na sala'}
        </Button>
      }
    >
      <CodeInput
        ref={field}
        label="Código da sala"
        length={roomCodeLength}
        splitAt={3}
        value={code}
        accept={codeChar}
        onChange={type}
        onText={paste}
        readOnly={busy}
        invalid={refused}
        describedBy={statusId}
      />
      {/* As tall as the room it will show, so the window keeps its size. */}
      <div id={statusId} aria-live="polite" className="flex h-[58px] flex-col justify-center">
        <Status status={status} error={error} onRetry={lookAgain} />
      </div>
      <AddressNotice />
    </Modal>
  )
}

/** A direct connection gives each PC the other's address. */
function AddressNotice() {
  return (
    <p className="flex items-start gap-2 text-xs leading-4 text-faint">
      <Info aria-hidden className="size-4 flex-none" />
      Quem está na sala recebe o IP da sua internet, para os PCs se conectarem direto. Entre só com quem você confia.
    </p>
  )
}

/** What is known of the code, with why joining or pasting failed in the place of the detail it corrects. */
function Status({ status, error, onRetry }: { status: CodeStatus; error: string; onRetry: () => void }) {
  switch (status.kind) {
    case 'empty':
      return <Failure>{error}</Failure>
    case 'looking':
      return (
        <span className="flex items-center gap-2 text-[13px] text-muted-foreground">
          <Spinner />
          {status.text}
        </span>
      )
    case 'missing':
      return <Failure>{error || status.text}</Failure>
    case 'error':
      return (
        <div className="flex animate-enter items-center justify-between gap-3">
          <span className="text-[13px] leading-[18px] text-danger">{error || status.text}</span>
          <Button variant="outline" size="sm" onClick={onRetry}>
            Tentar de novo
          </Button>
        </div>
      )
    default: {
      const full = status.kind === 'full'
      return (
        <div
          className={cn(
            'flex animate-enter items-center gap-3 rounded-xl border bg-surface-inset px-3 py-2.5',
            full ? 'border-warning-line' : 'border-line',
          )}
        >
          <Avatar nickname={status.owner} className="size-8 text-xs" />
          <span className="flex min-w-0 flex-col">
            <span title={status.name} className="truncate font-medium">
              {status.name}
            </span>
            {error ? (
              <span role="alert" title={error} className="truncate text-xs leading-4 text-danger">
                {error}
              </span>
            ) : (
              <span title={status.text} className={cn('truncate text-xs leading-4', full ? 'text-warning' : 'text-faint')}>
                {status.text}
              </span>
            )}
          </span>
        </div>
      )
    }
  }
}

/** A link to a room on a server this account isn't on. Signing out keeps it for the account signed into next. */
function Foreign({ link, state, onClose }: Dialog & { link: Link }) {
  return (
    <Modal
      title="Link de outro servidor"
      description="Você abriu o link de uma sala que não está no servidor da sua conta."
      onClose={onClose}
      actions={
        <>
          <Button variant="ghost" className="px-3.5" onClick={onClose}>
            Fechar
          </Button>
          <Button variant="outline" className="px-3.5" onClick={() => api.logout()}>
            Sair da conta
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-0.5 rounded-xl border border-line bg-surface-inset px-3.5 py-3">
        <span className="selectable truncate font-mono text-lg leading-6 tracking-[0.12em]">{showCode(link.code)}</span>
        <span className="text-xs leading-4 wrap-anywhere text-faint">sala em {link.server_host}</span>
      </div>
      <div
        role="note"
        className="flex items-start gap-3 rounded-xl border border-warning-line bg-warning/6 px-3.5 py-3 text-[13px] leading-[18px]"
      >
        <Info aria-hidden className="mt-px size-4 flex-none text-warning" />
        <span className="min-w-0 wrap-anywhere">
          Esse link é de uma sala em <b className="font-semibold">{link.server_host}</b>, e sua conta é de{' '}
          <b className="font-semibold">{state.server_host}</b>. Para entrar nela, saia da conta e entre com uma conta de lá.
        </span>
      </div>
    </Modal>
  )
}

function Failure({ children }: { children: string }) {
  if (!children) return null
  return (
    <p role="alert" className="text-[13px] leading-[18px] text-danger">
      {children}
    </p>
  )
}
