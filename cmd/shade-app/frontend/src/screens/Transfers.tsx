import { ArrowDownLeft, ArrowUpRight, Copy, Download, Network, Upload, X } from 'lucide-react'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { api, errorText, on, type State, type Transfer } from '../api'
import { NetworkBanner } from '../components/NetworkBanner'
import { Button, Card, cn, Dot, ErrorText, Field, Input } from '../components/ui'
import { fileCount, formatBytes } from '../format'
import { useTransfers } from '../store'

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

  return (
    <div className="flex flex-col gap-5">
      <div className="flex flex-col gap-1">
        <h1 className="text-[28px] font-semibold leading-[34px] tracking-tight">Transferências</h1>
        <span className="text-muted-foreground">
          Os arquivos vão direto de um PC para o outro e nunca passam pelo servidor.
        </span>
      </div>

      {blocked && <NetworkBanner state={state} />}

      {asking && (
        <Card className="flex items-center gap-3 px-5 py-4 animate-gv-rise">
          <Network className="size-4 text-muted-foreground" />
          <span className="flex-1 text-[13px] text-muted-foreground">
            A transferência passa pela rede das salas, que está desligada neste PC. Ligar agora?
          </span>
          <Button variant="ghost" onClick={() => setAsking(null)}>
            Agora não
          </Button>
          <Button variant="primary" onClick={() => start(asking, true)}>
            Ligar e continuar
          </Button>
        </Card>
      )}

      <div className={cn('grid grid-cols-2 gap-5', blocked && 'pointer-events-none opacity-50')}>
        <Card className="flex flex-col gap-4 p-6 animate-gv-rise">
          <div className="flex flex-col gap-1">
            <h2 className="text-xl font-semibold tracking-tight">Enviar</h2>
            <span className="text-muted-foreground">Você recebe um código de 4 dígitos para passar a quem recebe.</span>
          </div>
          <div
            id="send-drop"
            data-file-drop-target
            className="flex min-h-[150px] flex-col items-center justify-center gap-2 rounded-xl border border-dashed border-input px-4 text-center transition-colors [&.file-drop-target-active]:border-foreground [&.file-drop-target-active]:bg-accent"
          >
            <Upload className="size-5 text-muted-foreground" />
            <span className="font-medium">
              {busy !== 'send'
                ? 'Arraste arquivos ou pastas para cá'
                : turningOn
                  ? 'Ligando a rede das salas…'
                  : 'Preparando…'}
            </span>
            <span className="text-xs text-muted-foreground">Sem limite de tamanho. As pastas chegam como estão.</span>
          </div>
          <ErrorText>{error?.kind === 'send' && error.text}</ErrorText>
        </Card>

        <Card className="flex flex-col gap-4 p-6 animate-gv-rise [animation-delay:80ms]">
          <div className="flex flex-col gap-1">
            <h2 className="text-xl font-semibold tracking-tight">Receber</h2>
            <span className="text-muted-foreground">Digite o código que quem envia te passou.</span>
          </div>
          <form onSubmit={claim} className="flex flex-col gap-4">
            <Field label="Código de transferência">
              <Input
                inputMode="numeric"
                value={code}
                onChange={(e) => setCode(e.target.value.replace(/\D/g, '').slice(0, codeLength))}
                placeholder="0000"
                className="h-14 text-center font-mono text-2xl tracking-[0.3em]"
              />
            </Field>
            <ErrorText>{error?.kind === 'claim' && error.text}</ErrorText>
            <div className="flex justify-end">
              <Button variant="primary" type="submit" disabled={busy !== '' || code.length !== codeLength}>
                <Download />
                {busy !== 'claim' ? 'Continuar' : turningOn ? 'Ligando a rede das salas…' : 'Buscando…'}
              </Button>
            </div>
          </form>
        </Card>
      </div>

      {transfers.length > 0 && (
        <div className="flex flex-col gap-3">
          {[...transfers].reverse().map((t) => (
            <TransferCard key={t.id} transfer={t} />
          ))}
        </div>
      )}
    </div>
  )
}

const tone = {
  offered: 'warning',
  claimed: 'warning',
  connecting: 'warning',
  moving: 'download',
  done: 'success',
  failed: 'destructive',
  cancelled: 'muted',
} as const

function TransferCard({ transfer: t }: { transfer: Transfer }) {
  const [error, setError] = useState('')
  const sending = t.role === 'sender'
  const peer = t.peer || 'a outra pessoa'
  const ended = t.stage === 'done' || t.stage === 'failed' || t.stage === 'cancelled'
  const act = (call: Promise<unknown>) => {
    setError('')
    call.catch((err: unknown) => setError(errorText(err)))
  }

  const size = `${fileCount(t.files)} (${formatBytes(t.bytes)})`
  const title = sending ? `Enviar ${size}` : `${size} de ${peer}`

  let text: string
  switch (t.stage) {
    case 'offered':
      text = `Passe o código para quem vai receber. Vale até ${clock(t.expires_at)}, uma vez só.`
      break
    case 'claimed':
      text = sending ? `${peer} usou o código. Esperando aceitar…` : `${peer} quer te mandar ${size}.`
      break
    case 'connecting':
      text = `Conectando direto com o PC de ${peer}…`
      break
    case 'moving':
      text = t.progress
        ? `${sending ? 'Enviando' : 'Recebendo'} ${t.progress.file} de ${t.progress.files}: ${t.progress.path}`
        : sending
          ? 'Enviando…'
          : 'Recebendo…'
      break
    case 'done':
      text = sending
        ? `Pronto: ${fileCount(t.files)} ${t.files === 1 ? 'enviado' : 'enviados'} para ${peer}.`
        : `Pronto: salvo em ${t.dir ?? ''}${t.saved?.length ? ` (${t.saved.join(', ')})` : ''}.`
      break
    case 'failed':
      text = t.error ?? 'A transferência falhou.'
      break
    default:
      text = 'Transferência cancelada.'
  }

  const progress = t.progress && t.progress.total > 0 ? t.progress.done / t.progress.total : t.stage === 'done' ? 1 : 0

  return (
    <Card className="flex flex-col gap-3 px-5 py-4 animate-gv-rise">
      <div className="flex items-center gap-3">
        {sending ? (
          <ArrowUpRight className="size-4 text-muted-foreground" />
        ) : (
          <ArrowDownLeft className="size-4 text-muted-foreground" />
        )}
        <span className="flex-1 font-medium">{title}</span>
        <Dot tone={tone[t.stage]} live={!ended} />
      </div>

      {t.stage === 'offered' && t.code && (
        <div className="flex items-center gap-3">
          <span className="selectable font-mono text-4xl font-semibold tracking-[0.3em]">{t.code}</span>
          <Button variant="ghost" onClick={() => act(api.copyText(t.code ?? ''))}>
            <Copy />
            Copiar
          </Button>
        </div>
      )}

      <span className={cn('selectable text-[13px]', t.stage === 'failed' ? 'text-destructive' : 'text-muted-foreground')}>
        {text}
      </span>

      {(t.stage === 'moving' || (t.stage === 'done' && t.progress)) && (
        <div className="flex flex-col gap-1.5">
          <div className="h-1.5 overflow-hidden rounded-full bg-muted">
            <div
              className="h-full rounded-full bg-download transition-[width]"
              style={{ width: `${Math.round(progress * 100)}%` }}
            />
          </div>
          {t.progress && (
            <span className="text-xs text-muted-foreground">
              {formatBytes(t.progress.done)} de {formatBytes(t.progress.total)}
            </span>
          )}
        </div>
      )}

      <ErrorText>{error}</ErrorText>
      <div className="flex justify-end gap-2">
        {t.stage === 'claimed' && !sending ? (
          <>
            <Button variant="ghost" onClick={() => act(api.declineTransfer(t.id))}>
              Recusar
            </Button>
            <Button variant="primary" onClick={() => act(api.acceptTransfer(t.id))}>
              <Download />
              Receber
            </Button>
          </>
        ) : ended ? (
          <Button variant="ghost" onClick={() => act(api.dismissTransfer(t.id))}>
            <X />
            Fechar
          </Button>
        ) : (
          <Button variant="danger" onClick={() => act(api.cancelTransfer(t.id))}>
            Cancelar
          </Button>
        )}
      </div>
    </Card>
  )
}

function clock(iso?: string): string {
  if (!iso) return ''
  return new Date(iso).toLocaleTimeString('pt-BR', { hour: '2-digit', minute: '2-digit' })
}
