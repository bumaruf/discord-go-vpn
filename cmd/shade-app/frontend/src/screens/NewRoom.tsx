import { ArrowLeft, LogIn, Plus } from 'lucide-react'
import { useEffect, useState, type FormEvent } from 'react'
import { api, errorText, type RoomPreview, type State } from '../api'
import type { Screen } from '../App'
import { Avatar, Button, Card, ErrorText, Field, Input } from '../components/ui'
import { cleanCode, showCode } from '../format'
import { Limits, serverDefaultLimit } from './RoomView'

const codeLength = 6

/** Create a room, or join one by its code; a room link opens the second half filled in. */
export function NewRoom({
  initial,
  state,
  go,
}: {
  initial: { mode: 'create' | 'join'; code?: string; elsewhere?: string }
  state: State
  go: (s: Screen) => void
}) {
  return (
    <div className="flex flex-col gap-5">
      <button
        type="button"
        onClick={() => go({ name: 'rooms' })}
        className="inline-flex items-center gap-1 self-start text-[13px] text-muted-foreground hover:text-foreground"
      >
        <ArrowLeft className="size-3.5" />
        Salas
      </button>
      <div className="grid grid-cols-2 gap-5">
        <Create go={go} focus={initial.mode === 'create'} />
        <Join
          key={initial.code}
          go={go}
          initialCode={initial.code}
          elsewhere={initial.elsewhere}
          signedIn={state.server}
          focus={initial.mode === 'join'}
        />
      </div>
    </div>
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
      const link = state.pages ? `${state.pages}/s/${encodeURIComponent(room.code)}` : ''
      await api.copyText(
        link
          ? `Entra na minha sala "${room.name}" no Shade: ${link}`
          : `Entra na minha sala "${room.name}" no Shade com o código ${showCode(room.code)}`,
      )
      go({ name: 'room', id: room.id })
    } catch (err) {
      setError(errorText(err))
      setBusy(false)
    }
  }

  return (
    <Card className="flex flex-col gap-5 p-6 animate-gv-rise">
      <div className="flex flex-col gap-1">
        <h1 className="text-xl font-semibold tracking-tight">Criar sala</h1>
        <span className="text-muted-foreground">Você vira o dono e recebe o código para convidar.</span>
      </div>
      <form onSubmit={submit} className="flex flex-col gap-4">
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
        <Field label="Limite de pessoas">
          <Limits value={max} onChange={setMax} offerServerDefault />
        </Field>
        <ErrorText>{error}</ErrorText>
        <div className="flex justify-end gap-2">
          <Button variant="ghost" onClick={() => go({ name: 'rooms' })}>
            Cancelar
          </Button>
          <Button variant="primary" type="submit" disabled={busy || !name.trim()}>
            <Plus />
            Criar e copiar convite
          </Button>
        </div>
      </form>
    </Card>
  )
}

function Join({
  go,
  initialCode,
  elsewhere,
  signedIn,
  focus,
}: {
  go: (s: Screen) => void
  initialCode?: string
  elsewhere?: string
  signedIn: string
  focus: boolean
}) {
  const [code, setCode] = useState(cleanCode(initialCode ?? ''))
  // The link's code means nothing on this account's server; one typed by hand is looked up here.
  const foreign = Boolean(elsewhere) && code === cleanCode(initialCode ?? '')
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

  const full = preview !== null && preview.members >= preview.max_members

  return (
    <Card className="flex flex-col gap-5 p-6 animate-gv-rise [animation-delay:80ms]">
      <div className="flex flex-col gap-1">
        <h1 className="text-xl font-semibold tracking-tight">Entrar com código</h1>
        <span className="text-muted-foreground">Ou só abra o link que te mandaram.</span>
      </div>
      <form onSubmit={join} className="flex flex-col gap-4">
        <Field label="Código da sala">
          <Input
            autoFocus={focus}
            value={showCode(code)}
            onChange={(e) => type(e.target.value)}
            placeholder="K7Q-4MX"
            className="h-14 text-center font-mono text-2xl tracking-[0.3em] uppercase"
          />
        </Field>
        {preview && (
          <div className="flex items-center gap-3 rounded-xl border border-border px-4 py-3 animate-gv-rise">
            <Avatar name={preview.owner_nickname} />
            <div className="flex flex-col">
              <span className="font-medium">{preview.name}</span>
              <span className="text-xs text-muted-foreground">
                de {preview.owner_nickname} · {preview.members} de {preview.max_members}
                {full ? ' · lotada' : ` · ${preview.max_members - preview.members} vaga${preview.max_members - preview.members === 1 ? '' : 's'}`}
              </span>
            </div>
          </div>
        )}
        {foreign && (
          <p className="text-[13px] text-muted-foreground">
            Esse link é de uma sala em {elsewhere}, e sua conta é de {signedIn.replace(/^https:\/\//, '')}. Para
            entrar nela, saia da conta e entre com uma conta de lá.
          </p>
        )}
        <ErrorText>{error}</ErrorText>
        <div className="flex justify-end">
          <Button variant="primary" type="submit" disabled={busy || !preview || full}>
            <LogIn />
            Entrar na sala
          </Button>
        </div>
      </form>
    </Card>
  )
}
