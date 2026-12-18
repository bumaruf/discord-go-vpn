import { LogIn, Plus } from 'lucide-react'
import { useEffect, useState, type FormEvent, type ReactNode } from 'react'
import { api, errorText, type Link, type RoomPreview, type State } from '../api'
import type { Screen } from '../App'
import { Limits, serverDefaultLimit } from '../components/Limits'
import { PageHeader } from '../components/PageHeader'
import { Avatar, Button, Card, ErrorText, Field, Input } from '../components/ui'
import { cleanCode, showCode } from '../format'
import { inviteText, seats } from '../rooms'

const codeLength = 6

/** Create a room, or join one by its code; a room link opens the second half filled in. */
export function NewRoom({
  initial,
  state,
  go,
}: {
  initial: { mode: 'create' | 'join'; link?: Link }
  state: State
  go: (s: Screen) => void
}) {
  return (
    <>
      <PageHeader title="Nova sala" back={{ label: 'Salas', onClick: () => go({ name: 'rooms' }) }} />
      <div className="grid grid-cols-2 items-start gap-4">
        <Create go={go} focus={initial.mode === 'create'} />
        <Join key={initial.link?.code} go={go} link={initial.link} state={state} focus={initial.mode === 'join'} />
      </div>
    </>
  )
}

function FormCard({
  title,
  description,
  onSubmit,
  children,
}: {
  title: string
  description: string
  onSubmit: (e: FormEvent) => void
  children: ReactNode
}) {
  return (
    <Card className="p-4">
      <form onSubmit={onSubmit} className="flex flex-col gap-4">
        <div className="flex flex-col gap-1">
          <h2 className="text-base leading-5 font-medium">{title}</h2>
          <p className="text-muted-foreground">{description}</p>
        </div>
        {children}
      </form>
    </Card>
  )
}

function Create({ go, focus }: { go: (s: Screen) => void; focus: boolean }) {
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
      await api.copyText(inviteText(room, state.pages))
      go({ name: 'room', id: room.id })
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
        <Button variant="ghost" onClick={() => go({ name: 'rooms' })}>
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
  go,
  link,
  state,
  focus,
}: {
  go: (s: Screen) => void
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
      go({ name: 'room', id: room.id })
    } catch (err) {
      setError(errorText(err))
      setBusy(false)
    }
  }

  const seat = preview && seats(preview)

  return (
    <FormCard title="Entrar com código" description="Ou só abra o link que te mandaram." onSubmit={join}>
      <Field label="Código da sala">
        <Input
          autoFocus={focus}
          value={showCode(code)}
          onChange={(e) => type(e.target.value)}
          placeholder="K7Q-4MX"
          className="h-11 text-center font-mono text-xl tracking-[0.3em] uppercase"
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
