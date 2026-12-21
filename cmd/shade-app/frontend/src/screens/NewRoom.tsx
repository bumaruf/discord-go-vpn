import { LogIn, Plus } from 'lucide-react'
import { useEffect, useState, type FormEvent } from 'react'
import { api, errorText, type Link, type Room, type RoomPreview, type State } from '../api'
import { Limits, serverDefaultLimit } from '../components/Limits'
import { Overlay } from '../components/Overlay'
import { PageHeader } from '../components/PageHeader'
import { toast } from '../components/toast'
import { Avatar, Button, CodeInput, ErrorText, Field, FormCard, Input } from '../components/ui'
import { cleanCode, showCode } from '../format'
import { invitationText, seats } from '../rooms'

const codeLength = 6

type Entered = (room: Room) => Promise<void>

/** Create a room, or join one by its code; a room link opens the second half filled in. Covers the rooms until it is closed. */
export function NewRoom({
  initial,
  state,
  onEntered,
  onClose,
}: {
  initial: { mode: 'create' | 'join'; link?: Link }
  state: State
  /** The person is in the room, created or joined; the rooms open on it. */
  onEntered: Entered
  onClose: () => void
}) {
  return (
    <Overlay scrim="bg-background" className="w-full overflow-y-auto" onClose={onClose}>
      {(titleId) => (
        <div className="mx-auto flex w-full max-w-[960px] flex-col gap-4 px-6 pt-4 pb-5">
          <PageHeader title={<span id={titleId}>Nova sala</span>} back={{ label: 'Salas', onClick: onClose }} />
          <div className="grid grid-cols-2 items-start gap-4">
            <Create onEntered={onEntered} onClose={onClose} focus={initial.mode === 'create'} />
            <Join
              key={initial.link?.code}
              onEntered={onEntered}
              link={initial.link}
              state={state}
              focus={initial.mode === 'join'}
            />
          </div>
        </div>
      )}
    </Overlay>
  )
}

function Create({ onEntered, onClose, focus }: { onEntered: Entered; onClose: () => void; focus: boolean }) {
  const [name, setName] = useState('')
  const [max, setMax] = useState(serverDefaultLimit)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  async function submit(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      const room = await api.createRoom(name.trim(), max)
      const state = await api.state()
      const copied = await api.copyText(invitationText(room, state.pages))
      toast(copied ? 'Sala criada, convite copiado' : 'Sala criada')
      await onEntered(room)
    } catch (err) {
      setError(errorText(err))
      setBusy(false)
    }
  }

  return (
    <FormCard title="Criar sala" description="Você vira o dono e recebe o código para convidar." onSubmit={submit}>
      <Field label="Nome da sala">
        <Input
          required
          autoFocus={focus}
          maxLength={40}
          placeholder="Sexta do Valheim"
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
      </Field>
      <Limits value={max} onChange={setMax} offerServerDefault />
      <ErrorText>{error}</ErrorText>
      <div className="flex justify-end gap-2">
        <Button variant="ghost" onClick={onClose}>
          Cancelar
        </Button>
        <Button type="submit" disabled={busy || !name.trim()}>
          <Plus />
          Criar e copiar convite
        </Button>
      </div>
    </FormCard>
  )
}

function Join({
  onEntered,
  link,
  state,
  focus,
}: {
  onEntered: Entered
  link?: Link
  state: State
  focus: boolean
}) {
  const [code, setCode] = useState(cleanCode(link?.code ?? ''))
  // A link from another server than the account's names a room this one doesn't have; a code
  // typed by hand is looked up here. Go spells both servers alike.
  const foreign = Boolean(link?.server) && link?.server !== state.server && code === cleanCode(link?.code ?? '')
  const [preview, setPreview] = useState<RoomPreview | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    setPreview(null)
    setError('')
    if (code.length !== codeLength || foreign) return
    let alive = true
    api
      .previewRoom(showCode(code))
      .then((p) => alive && setPreview(p))
      .catch((err: unknown) => alive && setError(errorText(err)))
    return () => {
      alive = false
    }
  }, [code, foreign])

  function type(value: string) {
    if (!value.includes('://')) {
      setCode(cleanCode(value).slice(0, codeLength))
      return
    }
    // A pasted link comes back as the app's link event, which reopens this screen with its code.
    api.openLink(value).then((ok) => !ok && setError('Esse link não é de uma sala. Cole o código ou o link da sala.'))
  }

  async function join(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      const room = await api.joinRoom(showCode(code))
      await onEntered(room)
    } catch (err) {
      setError(errorText(err))
      setBusy(false)
    }
  }

  const seat = preview && seats(preview)

  return (
    <FormCard title="Entrar com código" description="Ou só abra o link que te mandaram." onSubmit={join}>
      <Field label="Código da sala">
        <CodeInput
          autoFocus={focus}
          value={showCode(code)}
          onChange={(e) => type(e.target.value)}
          placeholder="K7Q-4MX"
          className="uppercase"
        />
      </Field>
      {preview && seat && (
        <div className="flex items-center gap-2.5 rounded-[10px] border border-border px-3 py-2.5">
          <Avatar name={preview.owner_nickname} className="size-7 text-[11px]" />
          <div className="flex min-w-0 flex-col">
            <span className="truncate font-medium">{preview.name}</span>
            <span className="text-xs text-muted-foreground">{seat.text}</span>
          </div>
        </div>
      )}
      {foreign && (
        <p className="text-[13px] text-muted-foreground">
          Esse link é de uma sala em {link?.server_host}, e sua conta é de {state.server_host}. Para entrar nela, saia
          da conta e entre com uma conta de lá.
        </p>
      )}
      <ErrorText>{error}</ErrorText>
      <div className="flex justify-end">
        <Button type="submit" disabled={busy || !seat || seat.full}>
          <LogIn />
          Entrar na sala
        </Button>
      </div>
    </FormCard>
  )
}
