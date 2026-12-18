import { ArrowDownLeft, ArrowUpRight, Check, Copy, Download, Network, Upload, X } from 'lucide-react'
import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { api, errorText, on, type State, type Transfer } from '../api'
import { NetworkBanner } from '../components/NetworkBanner'
import { PageHeader } from '../components/PageHeader'
import { ProgressBar } from '../components/ProgressBar'
import { Alert, Button, Card, cn, Dot, ErrorText, Field, Input } from '../components/ui'
import { useCopy } from '../components/useCopy'
import { useTransfers } from '../store'
import { transferView } from '../transfer'

const codeLength = 4

type Pending = { kind: 'send'; paths: string[] } | { kind: 'claim'; code: string }

/** Send dragged files to another PC with a 4-digit code, or receive with one. */
export function Transfers({ state }: { state: State }) {
  const transfers = useTransfers()
  const blocked = state.network.state === 'no_service' || state.network.state === 'unavailable'
  // An action asked while the room interface is off waits here for the person's yes.
  const [asking, setAsking] = useState<Pending | null>(null)
  const [busy, setBusy] = useState<'' | Pending['kind']>('')
  const [turningOn, setTurningOn] = useState(false)
  const [error, setError] = useState<{ kind: Pending['kind']; text: string } | null>(null)
  const [code, setCode] = useState('')

  async function start(action: Pending, turnOnRooms: boolean) {
    if (state.network.state === 'off' && !turnOnRooms) {
      setAsking(action)
      return
    }
    setAsking(null)
    setError(null)
    setBusy(action.kind)
    setTurningOn(turnOnRooms)
    try {
      if (action.kind === 'send') await api.sendFiles(action.paths, turnOnRooms)
      else {
        await api.claimTransfer(action.code, turnOnRooms)
        setCode('')
      }
    } catch (err) {
      setError({ kind: action.kind, text: errorText(err) })
    } finally {
      setBusy('')
    }
  }

  // The listener outlives renders; it starts with what the latest render knows.
  const dropped = useRef((_: string[]) => {})
  dropped.current = (paths) => {
    if (!blocked && busy === '') start({ kind: 'send', paths }, false)
  }
  useEffect(() => on<string[] | null>('files_dropped', (paths) => paths?.length && dropped.current(paths)), [])

  function claim(e: FormEvent) {
    e.preventDefault()
    start({ kind: 'claim', code }, false)
  }

  const working = (label: string) => (turningOn ? 'Ligando a rede das salas…' : label)

  return (
    <>
      <PageHeader
        title="Transferências"
        description="Os arquivos vão direto de um PC para o outro e nunca passam pelo servidor."
      />

      {blocked && <NetworkBanner state={state} />}

      {asking && (
        <Alert
          icon={<Network className="size-4 flex-none text-muted-foreground" />}
          action={
            <>
              <Button variant="ghost" onClick={() => setAsking(null)}>
                Agora não
              </Button>
              <Button onClick={() => start(asking, true)}>Ligar e continuar</Button>
            </>
          }
        >
          A transferência passa pela rede das salas, que está desligada neste PC. Ligar agora?
        </Alert>
      )}

      <div className={cn('grid flex-none grid-cols-2 gap-4', blocked && 'pointer-events-none opacity-50')}>
        <FormCard title="Enviar" description="Você recebe um código de 4 dígitos para passar a quem recebe.">
          <div
            id="send-drop"
            data-file-drop-target
            className="flex flex-1 flex-col items-center justify-center gap-1 rounded-lg border border-dashed border-input px-3 py-2.5 text-center [&.file-drop-target-active]:border-foreground [&.file-drop-target-active]:bg-accent"
          >
            <span className="flex items-center gap-2 font-medium">
              <Upload className="size-4 text-muted-foreground" />
              {busy === 'send' ? working('Preparando…') : 'Arraste arquivos ou pastas para cá'}
            </span>
            <span className="text-xs text-muted-foreground">Sem limite de tamanho. As pastas chegam como estão.</span>
          </div>
          <ErrorText>{error?.kind === 'send' && error.text}</ErrorText>
        </FormCard>

        <FormCard title="Receber" description="Digite o código que quem envia te passou.">
          <form onSubmit={claim} className="mt-auto flex items-end gap-2">
            <div className="min-w-0 flex-1">
              <Field label="Código de transferência">
                <Input
                  inputMode="numeric"
                  value={code}
                  onChange={(e) => setCode(e.target.value.replace(/\D/g, '').slice(0, codeLength))}
                  placeholder="0000"
                  className="h-11 text-center font-mono text-xl tracking-[0.3em]"
                />
              </Field>
            </div>
            {/* Centered on the taller code field. */}
            <Button type="submit" className="mb-1.5" disabled={busy !== '' || code.length !== codeLength}>
              <Download />
              {busy === 'claim' ? working('Buscando…') : 'Continuar'}
            </Button>
          </form>
          <ErrorText>{error?.kind === 'claim' && error.text}</ErrorText>
        </FormCard>
      </div>

      {transfers.length > 0 && (
        <ul aria-label="Transferências" className="flex flex-col gap-2">
          {[...transfers].reverse().map((t) => (
            <li key={t.id}>
              <TransferCard transfer={t} />
            </li>
          ))}
        </ul>
      )}
    </>
  )
}

function FormCard({ title, description, children }: { title: string; description: string; children: ReactNode }) {
  return (
    <Card className="flex flex-col gap-4 p-4">
      <div className="flex flex-col gap-1">
        <h2 className="text-base leading-5 font-medium">{title}</h2>
        <p className="text-muted-foreground">{description}</p>
      </div>
      {children}
    </Card>
  )
}

function TransferCard({ transfer: t }: { transfer: Transfer }) {
  const v = transferView(t)
  const { copied, copy } = useCopy()
  const [error, setError] = useState('')
  const act = (call: Promise<unknown>) => {
    setError('')
    call.catch((err: unknown) => setError(errorText(err)))
  }
  const Direction = t.role === 'sender' ? ArrowUpRight : ArrowDownLeft

  return (
    <Card className="flex items-center gap-3 px-4 py-2.5">
      <Direction className="size-4 flex-none text-muted-foreground" />

      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <div className="flex items-center gap-2">
          <Dot tone={v.tone} live={v.live} />
          <span className="min-w-0 flex-1 truncate font-medium">{v.title}</span>
          {v.progress?.bytes && (
            <span className="flex-none text-xs text-muted-foreground tabular-nums">{v.progress.bytes}</span>
          )}
        </div>
        <span
          className={cn(
            'selectable text-[13px]',
            // The path changes with every file, so it stays on one line instead of moving the list.
            t.stage === 'moving' ? 'truncate' : 'break-words',
            v.failed ? 'text-destructive' : 'text-muted-foreground',
          )}
        >
          {v.text}
        </span>
        {v.progress && <ProgressBar percent={v.progress.percent} className="mt-1" />}
        <ErrorText>{error}</ErrorText>
      </div>

      {v.code && (
        <span className="selectable flex-none font-mono text-2xl font-semibold tracking-[0.12em]">{v.code}</span>
      )}

      <div className="flex flex-none gap-2">
        {v.code && (
          <Button variant="outline" onClick={() => act(copy(t.id, v.code ?? ''))}>
            {copied === t.id ? <Check /> : <Copy />}
            {copied === t.id ? 'Copiado' : 'Copiar'}
          </Button>
        )}
        {v.actions === 'answer' && (
          <>
            <Button variant="ghost" onClick={() => act(api.declineTransfer(t.id))}>
              Recusar
            </Button>
            <Button onClick={() => act(api.acceptTransfer(t.id))}>
              <Download />
              Receber
            </Button>
          </>
        )}
        {v.actions === 'dismiss' && (
          <Button variant="ghost" onClick={() => act(api.dismissTransfer(t.id))}>
            <X />
            Fechar
          </Button>
        )}
        {v.actions === 'cancel' && (
          <Button variant="destructive" onClick={() => act(api.cancelTransfer(t.id))}>
            Cancelar
          </Button>
        )}
      </div>
    </Card>
  )
}
