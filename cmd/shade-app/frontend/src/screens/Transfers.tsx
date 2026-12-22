import { Copy, Download, File, Folder, Link, RotateCw, Upload, X } from 'lucide-react'
import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { api, errorText, on, type State, type Transfer } from '../api'
import { Avatar } from '../components/Avatar'
import { Button } from '../components/Button'
import { CodeBoxes } from '../components/CodeBoxes'
import { cn } from '../components/cn'
import { ErrorLine } from '../components/ErrorLine'
import { NetworkNotice, NoRoomsOnServer } from '../components/NetworkNotice'
import { ProgressBar } from '../components/ProgressBar'
import { Tabs, tabId } from '../components/Tabs'
import { TextField } from '../components/TextField'
import { toast } from '../components/toast'
import { useCopy } from '../components/useCopy'
import { useNow } from '../components/useNow'
import { speed, transferView, type TransferView } from '../transfer'
import type { Side, Transfers as Sides } from '../useTransfers'
import { ShareLink } from './ShareLink'

const codeLength = 4
const panelId = 'transfer-panel'
const sides: { value: Side; label: string }[] = [
  { value: 'send', label: 'Enviar' },
  { value: 'receive', label: 'Receber' },
]

/** Send dragged or picked files to another PC with a 4-digit code, or receive with one, a step at a time. */
export function Transfers({ state, transfers, settled }: { state: State; transfers: Sides; settled: boolean }) {
  const { side, show, sending, receiving } = transfers
  const now = useNow()
  const noService = state.network.state === 'no_service'
  const networkUp = state.network.state === 'connected'

  const current = side === 'send' ? sending : receiving
  const view = current && transferView(current, { networkUp, speed: speed(transfers.samples[current.id] ?? [], now) })
  // Before the offer comes there is nothing to show of it but the code typed.
  const claiming = side === 'receive' && current?.stage === 'starting'

  const panel = useRef<HTMLDivElement>(null)
  // The button just pressed goes away with its step: the keyboard stays where the next one is.
  useEffect(() => {
    if (document.activeElement !== document.body) return
    const field = panel.current?.querySelector('input')
    ;(field ?? panel.current)?.focus()
  }, [current?.stage])

  if (state.network.state === 'unavailable') return <NoRoomsOnServer />

  return (
    <div className="mx-auto flex w-full max-w-[560px] flex-col gap-[18px] pt-1.5">
      <div className="flex items-end justify-between gap-4">
        <div className="flex flex-col gap-0.5">
          <h1 className="text-[22px] leading-7 font-semibold tracking-[-0.025em]">Arquivos</h1>
          <p className="text-[13px] leading-[18px] text-muted-foreground">
            Vão direto de um PC para o outro, sem passar pelo servidor.
          </p>
        </div>
        <Tabs tabs={sides} value={side} onChange={show} label="Enviar ou receber" panelId={panelId} />
      </div>

      {/* Always here, because a screen reader skips a live region that arrives with its text. */}
      <p aria-live="polite" className="sr-only">
        {view && [view.title, view.text].filter(Boolean).join('. ')}
      </p>

      {noService && <NetworkNotice state={state} settled={settled} />}

      <div
        ref={panel}
        id={panelId}
        role="tabpanel"
        aria-labelledby={tabId(panelId, side)}
        tabIndex={-1}
        className="flex flex-col outline-none"
      >
        {current && view && !claiming ? (
          <TransferCard key={side} transfer={current} view={view} transfers={transfers} networkUp={networkUp} />
        ) : side === 'send' ? (
          <DropZone transfers={transfers} blocked={noService} />
        ) : (
          <CodeForm transfers={transfers} blocked={noService} starting={current} wait={view} />
        )}
        {side === 'send' && <ShareLink idle={!current} />}
      </div>
    </div>
  )
}

function DropZone({ transfers, blocked }: { transfers: Sides; blocked: boolean }) {
  const busy = transfers.busy.send
  const free = !blocked && !busy && !transfers.picking

  // The listener outlives renders; it sends with what the latest render knows.
  const dropped = useRef((_: string[]) => {})
  useEffect(() => {
    dropped.current = (paths) => free && transfers.send(paths)
  })
  useEffect(() => on<string[] | null>('files_dropped', (paths) => paths?.length && dropped.current(paths)), [])

  return (
    <div className="flex animate-enter flex-col gap-3">
      <div
        id="send-drop"
        data-file-drop-target={free ? '' : undefined}
        className={cn(
          'flex h-[300px] flex-col items-center justify-center gap-3.5 rounded-[18px] border border-dashed border-line-toast bg-surface-sunken p-6 text-center transition-colors duration-200',
          '[&.file-drop-target-active]:border-ring [&.file-drop-target-active]:bg-ring/6',
          blocked && 'opacity-50',
        )}
      >
        <span
          aria-hidden
          className="flex size-14 items-center justify-center rounded-full border border-line-control bg-surface-overlay shadow-medallion"
        >
          <Upload className="size-[22px]" strokeWidth={1.8} />
        </span>
        <div className="flex flex-col gap-1">
          <span className="text-base leading-[22px] font-medium">
            {busy ? 'Preparando…' : 'Solte arquivos ou pastas aqui'}
          </span>
          <span className="text-[13px] leading-[18px] text-muted-foreground">
            Sem limite de tamanho. Você recebe um código para passar a quem vai receber.
          </span>
        </div>
        <Button variant="outline" busy={!free} disabled={blocked} onClick={transfers.pick}>
          Escolher arquivos
        </Button>
      </div>
      <ErrorLine>{transfers.error.send}</ErrorLine>
    </div>
  )
}

function CodeForm({
  transfers,
  blocked,
  starting,
  wait,
}: {
  transfers: Sides
  blocked: boolean
  starting?: Transfer
  wait?: TransferView
}) {
  const { code, setCode, claim } = transfers
  const busy = transfers.busy.receive || !!starting

  function submit(e: FormEvent) {
    e.preventDefault()
    claim()
  }

  return (
    <form onSubmit={submit} className={cn(card, 'gap-3.5')}>
      <TextField
        size="digits"
        label="Código de 4 dígitos"
        inputMode="numeric"
        autoComplete="off"
        placeholder="0000"
        value={code}
        readOnly={busy}
        disabled={blocked}
        onChange={(e) => setCode(e.target.value.replace(/\D/g, '').slice(0, codeLength))}
        error={transfers.error.receive}
      />
      <div className="flex items-center justify-between gap-3">
        <span className="text-xs leading-4 text-faint">
          {wait ? [wait.text, wait.hint].filter(Boolean).join(' ') : 'Quem envia vê o código na própria tela.'}
        </span>
        <div className="flex gap-2">
          {starting && <CancelButton transfer={starting} size="md" />}
          <Button type="submit" busy={busy} disabled={blocked || code.length !== codeLength}>
            {busy ? 'Buscando…' : 'Continuar'}
          </Button>
        </div>
      </div>
    </form>
  )
}

const card = 'flex animate-enter flex-col rounded-[18px] border border-line bg-card p-5 shadow-raised'

function TransferCard({
  transfer: t,
  view: v,
  transfers,
  networkUp,
}: {
  transfer: Transfer
  view: TransferView
  transfers: Sides
  networkUp: boolean
}) {
  return (
    <section aria-label={v.name} className={cn(card, 'gap-[18px]')}>
      {v.asker !== undefined && (
        <div className="flex items-center gap-2.5">
          <Avatar nickname={v.asker} />
          <span className="min-w-0 truncate text-base leading-[22px] font-medium">{v.text}</span>
        </div>
      )}

      <div className="flex items-center gap-3">
        <span
          aria-hidden
          className="flex size-10 flex-none items-center justify-center rounded-[10px] border border-line bg-popover text-muted-foreground [&_svg]:size-[18px]"
        >
          {v.folder ? <Folder strokeWidth={1.8} /> : <File strokeWidth={1.8} />}
        </span>
        <div className="flex min-w-0 flex-1 flex-col">
          <span title={v.name} className="truncate font-medium">
            {v.name}
          </span>
          <span className="text-xs leading-4 text-faint">{v.detail}</span>
        </div>
        {v.cancellable && <CancelButton transfer={t} />}
      </div>

      <div aria-hidden className="h-px bg-line-faint" />

      {v.code && <Code code={v.code} />}
      {v.step === 'waiting' && <Waiting view={v} />}
      {v.step === 'answer' && <Answer transfer={t} networkUp={networkUp} />}
      {v.step === 'moving' && <Moving view={v} />}
      {v.step === 'done' && <Done view={v} close={() => transfers.close(transfers.side, t.id)} />}
      {v.step === 'failed' && <Failed transfer={t} view={v} transfers={transfers} />}
    </section>
  )
}

/** Runs what a button asks of Go, which keeps it pressed until it answers, and says why it failed. */
function useAct() {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  async function act(call: () => Promise<unknown>, onDone?: () => void) {
    setBusy(true)
    setError('')
    try {
      await call()
      onDone?.()
    } catch (err) {
      setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }
  return { busy, error, act }
}

/** Cancelling ends when the server hears it, which takes the transfer off the screen. */
function CancelButton({ transfer, size = 'sm' }: { transfer: Transfer; size?: 'sm' | 'md' }) {
  const [asked, setAsked] = useState(false)
  function cancel() {
    setAsked(true)
    api.cancelTransfer(transfer.id).catch((err: unknown) => {
      setAsked(false)
      toast(errorText(err), 'news')
    })
  }
  return (
    <Button variant="ghost" size={size} busy={asked} onClick={cancel} className="text-muted-foreground">
      {asked ? 'Cancelando…' : 'Cancelar'}
    </Button>
  )
}

function Code({ code }: { code: string }) {
  const { copy } = useCopy()
  const copyCode = async () => {
    if (await copy('code', code)) toast('Código copiado. Mande para quem vai receber.')
  }
  return (
    <div className="flex flex-col gap-2.5">
      <span className="text-xs leading-4 text-muted-foreground">Código para quem vai receber</span>
      <div className="flex items-center justify-between gap-4">
        <CodeBoxes code={code} onCard />
        <Button onClick={copyCode}>
          <Copy />
          Copiar código
        </Button>
      </div>
    </div>
  )
}

function Waiting({ view: v }: { view: TransferView }) {
  return (
    <div className="flex flex-col gap-2.5">
      <div className="flex items-center justify-between gap-3">
        <span className="flex min-w-0 items-center gap-2.5 text-[13px]">
          <span aria-hidden className="relative size-[7px] flex-none rounded-full bg-warning">
            <span className="absolute inset-0 animate-gv-ping rounded-full bg-warning opacity-70 motion-reduce:hidden" />
          </span>
          {v.text}
        </span>
        {v.hint && <span className="flex-none text-xs text-faint">{v.hint}</span>}
      </div>
      {v.notice && <DirectNotice>{v.notice}</DirectNotice>}
    </div>
  )
}

function DirectNotice({ children }: { children: ReactNode }) {
  return (
    <span className="flex items-center gap-2 text-xs leading-4 text-faint">
      <Link aria-hidden className="size-[13px] flex-none" />
      {children}
    </span>
  )
}

function Answer({ transfer: t, networkUp }: { transfer: Transfer; networkUp: boolean }) {
  const { busy, error, act } = useAct()
  return (
    <div className="flex flex-col gap-2.5">
      <div className="flex items-center justify-between gap-3">
        <span role="status" className="text-xs leading-4 text-faint">
          {busy && !networkUp ? 'Ligando a rede das salas… até 30 segundos' : 'Vai para a pasta Downloads/Shade.'}
        </span>
        <div className="flex gap-2">
          <Button
            variant="ghost"
            busy={busy}
            onClick={() => act(() => api.declineTransfer(t.id), () => toast('Pedido recusado'))}
          >
            Recusar
          </Button>
          <Button busy={busy} onClick={() => act(() => api.acceptTransfer(t.id))}>
            <Download />
            Receber
          </Button>
        </div>
      </div>
      <ErrorLine>{error}</ErrorLine>
    </div>
  )
}

function Moving({ view: v }: { view: TransferView }) {
  const percent = v.percent ?? 0
  return (
    <div className="flex flex-col gap-2.5">
      <div className="flex items-baseline justify-between gap-3">
        <span className="min-w-0 truncate text-[13px] text-muted-foreground">
          {v.text}
        </span>
        <span className="flex flex-none items-center gap-1.5 text-xs text-success">
          <span aria-hidden className="size-1.5 rounded-full bg-success" />
          direto
        </span>
      </div>
      <span aria-hidden className="text-[40px] leading-[44px] font-semibold tracking-[-0.03em] tabular-nums">
        {percent}%
      </span>
      <ProgressBar percent={percent} label={v.text} />
      <span className="font-mono text-xs text-faint tabular-nums">{v.bytes}</span>
      <DirectNotice>{v.notice}</DirectNotice>
    </div>
  )
}

function Outcome({ failed, title, children }: { failed?: boolean; title?: string; children: ReactNode }) {
  return (
    <>
      <span
        aria-hidden
        className={cn(
          'flex size-11 flex-none animate-badge items-center justify-center rounded-full',
          failed ? 'bg-destructive/10 text-danger inset-ring inset-ring-destructive/35' : 'bg-success/12 text-success inset-ring inset-ring-success/35',
        )}
      >
        {failed ? (
          <X className="size-5" strokeWidth={2.4} />
        ) : (
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.4" strokeLinecap="round" strokeLinejoin="round" className="size-[22px]">
            <path d="M20 6 9 17l-5-5" strokeDasharray="24" className="animate-draw" />
          </svg>
        )}
      </span>
      <span className="flex min-w-0 flex-1 flex-col">
        <span className="text-lg leading-6 font-semibold tracking-[-0.02em]">{title}</span>
        <span className="selectable text-[13px] leading-[18px] text-muted-foreground wrap-anywhere">{children}</span>
      </span>
    </>
  )
}

function Done({ view: v, close }: { view: TransferView; close: () => void }) {
  return (
    <div className="flex items-center gap-3.5">
      <Outcome title="Pronto">{v.text}</Outcome>
      <Button variant="outline" onClick={close}>
        {v.again}
      </Button>
    </div>
  )
}

function Failed({ transfer: t, view: v, transfers }: { transfer: Transfer; view: TransferView; transfers: Sides }) {
  const { side, busy, error, resend } = transfers
  const close = () => transfers.close(side, t.id)
  return (
    <div className="flex flex-col gap-3.5">
      <div className="flex items-center gap-3.5">
        <Outcome failed title={v.title}>
          {v.text}
        </Outcome>
      </div>
      {v.percent !== undefined && <ProgressBar percent={v.percent} label={v.title ?? ''} stopped />}
      <div className="flex justify-end gap-2">
        {t.role === 'sender' ? (
          <>
            <Button variant="ghost" busy={busy.send} onClick={close}>
              Fechar
            </Button>
            <Button busy={busy.send} onClick={() => resend(t.id)}>
              <RotateCw />
              Gerar outro código
            </Button>
          </>
        ) : (
          <Button onClick={close}>Digitar outro código</Button>
        )}
      </div>
      <ErrorLine>{error[side]}</ErrorLine>
    </div>
  )
}
