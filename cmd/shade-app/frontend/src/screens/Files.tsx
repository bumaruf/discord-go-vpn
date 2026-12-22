import { Check, Copy, Eye, File, FlaskConical, FolderArchive, Globe, HardDrive, Power, Unplug, Upload, X } from 'lucide-react'
import { useEffect, useRef, type ReactNode } from 'react'
import { on, type ShareLink } from '../api'
import { Button } from '../components/Button'
import { cn } from '../components/cn'
import { ErrorLine } from '../components/ErrorLine'
import { ProgressBar } from '../components/ProgressBar'
import { Spinner } from '../components/Spinner'
import { toast } from '../components/toast'
import { useCopy } from '../components/useCopy'
import { useNow } from '../components/useNow'
import { formatBytes, sentence } from '../format'
import { contentText, resultText, resultTitle, shareReport, speed, validUntil, type Sample } from '../shareLink'
import { useAppState } from '../store'
import type { useShareLink } from '../useShareLink'

/** Send files by a link, which whoever receives opens in a browser: drop them, then follow the link. */
export function Files({ shareLink }: { shareLink: ReturnType<typeof useShareLink> }) {
  const { link, samples, busy, collecting, error, share, pick, close } = shareLink

  const body = useRef<HTMLDivElement>(null)
  // The button just pressed goes away with its step: the keyboard stays where the next one is.
  const hadFocus = useRef(false)
  useEffect(() => {
    if (hadFocus.current && document.activeElement === document.body) body.current?.focus()
  }, [link?.stage])

  return (
    <div className="mx-auto flex w-full max-w-[600px] flex-col gap-4 pt-1.5">
      <div className="flex flex-col gap-0.5">
        <div className="flex items-center gap-2.5">
          <h1 className="text-[22px] leading-7 font-semibold tracking-[-0.025em]">Arquivos</h1>
          <span className="inline-flex h-[22px] items-center gap-1.5 rounded-md border border-dashed border-ring/45 pr-2 pl-1.5 text-xs text-ring">
            <FlaskConical aria-hidden className="size-3" />
            Experimental
          </span>
        </div>
        <p className="text-[13px] leading-[18px] text-muted-foreground">
          Quem recebe só abre o link no navegador e baixa, com ou sem o Shade.
        </p>
      </div>

      {/* Always here, because a screen reader skips a live region that arrives with its text. */}
      <p aria-live="polite" className="sr-only">
        {link && announcement(link)}
      </p>

      <div ref={body} tabIndex={-1} onFocus={() => (hadFocus.current = true)} className="flex flex-col gap-4 outline-none">
        {link ? (
          <LinkCard link={link} samples={samples} busy={busy} close={close} />
        ) : (
          <DropZone busy={busy} collecting={collecting} share={share} pick={pick} />
        )}
        <ErrorLine>{error}</ErrorLine>
        {!link && <Limits />}
      </div>
    </div>
  )
}

const stages = {
  preparing: 'Gerando o link…',
  ready: 'Esperando alguém abrir o link…',
  opened: 'Abriram o link. Falta a pessoa clicar em Baixar.',
  sending: 'Enviando para o navegador',
  ended: 'Envio cancelado e link encerrado.',
}

const failure = (link: ShareLink) => sentence(link.error || 'o link caiu')

function announcement(link: ShareLink): string {
  if (link.stage === 'failed') return failure(link)
  if (link.stage === 'ready' && link.last) return `${resultTitle(link.last)}. ${resultText(link.last, link)}`
  return stages[link.stage]
}

function DropZone({
  busy,
  collecting,
  share,
  pick,
}: {
  busy: boolean
  collecting: boolean
  share: (paths: string[]) => void
  pick: () => void
}) {
  // The listener outlives renders; it shares with what the latest render knows.
  const dropped = useRef((_: string[]) => {})
  useEffect(() => {
    dropped.current = (paths) => !busy && share(paths)
  })
  useEffect(() => on<string[] | null>('files_dropped', (paths) => paths?.length && dropped.current(paths)), [])

  return (
    <div
      id="send-drop"
      data-file-drop-target={busy ? undefined : ''}
      className={cn(
        'flex h-[260px] animate-enter flex-col items-center justify-center gap-3.5 rounded-[18px] border border-dashed border-line-toast bg-surface-sunken p-6 text-center transition-colors duration-200',
        '[&.file-drop-target-active]:border-ring [&.file-drop-target-active]:bg-ring/6',
      )}
    >
      <span
        aria-hidden
        className="flex size-14 items-center justify-center rounded-full border border-line-control bg-surface-overlay shadow-medallion"
      >
        {collecting ? <Spinner /> : <Upload className="size-[22px]" strokeWidth={1.8} />}
      </span>
      <div className="flex max-w-[380px] flex-col gap-1">
        <span role="status" className="text-base leading-[22px] font-medium">
          {collecting ? 'Preparando…' : 'Solte arquivos ou pastas aqui'}
        </span>
        <span className="text-[13px] leading-[18px] text-pretty text-muted-foreground">
          O Shade gera um link para você mandar. Uma pasta ou vários arquivos vão em um .zip só.
        </span>
      </div>
      <Button busy={busy} onClick={pick}>
        Escolher arquivos
      </Button>
    </div>
  )
}

/** What to know before choosing this way to send. */
function Limits() {
  return (
    <ul aria-label="Bom saber" className="grid animate-enter grid-cols-2 gap-x-6 gap-y-2.5 px-1">
      <Limit icon={<Power />}>Sai direto do seu PC: deixe o Shade aberto até o download acabar.</Limit>
      <Limit icon={<HardDrive />}>Acima de 500 MB, só baixa no Chrome ou no Edge de PC.</Limit>
      <Limit icon={<Unplug />}>Algumas redes não deixam conectar direto. Nelas, não funciona.</Limit>
      <Limit icon={<Eye />}>Você e quem baixa veem o IP um do outro.</Limit>
    </ul>
  )
}

function Limit({ icon, children }: { icon: ReactNode; children: ReactNode }) {
  return (
    <li className="flex gap-2.5 text-xs leading-[17px] text-pretty text-faint [&_svg]:mt-px [&_svg]:size-[15px] [&_svg]:flex-none">
      {icon}
      {children}
    </li>
  )
}

function LinkCard({ link, samples, busy, close }: { link: ShareLink; samples: Sample[]; busy: boolean; close: () => void }) {
  const sending = link.stage === 'sending'
  // A link to what changed only fails again.
  const works = !!link.url && link.last?.outcome !== 'file_changed'
  const over = link.stage === 'failed' || link.stage === 'ended'
  async function end() {
    await close()
    if (!sending) toast('Link encerrado')
  }
  return (
    <section
      aria-label={link.name}
      className="flex animate-enter flex-col gap-[18px] rounded-[18px] border border-line bg-card p-5 shadow-raised"
    >
      <div className="flex items-center gap-3">
        <span
          aria-hidden
          className="flex size-10 flex-none items-center justify-center rounded-[10px] border border-line bg-popover text-muted-foreground [&_svg]:size-[18px]"
        >
          {link.files ? <FolderArchive strokeWidth={1.8} /> : <File strokeWidth={1.8} />}
        </span>
        <div className="flex min-w-0 flex-1 flex-col">
          <span title={link.name} className="truncate font-medium">
            {link.name}
          </span>
          <span className="text-xs leading-4 text-faint">{contentText(link)}</span>
        </div>
        {over ? (
          <Button size="sm" variant="outline" busy={busy} onClick={close}>
            Fechar
          </Button>
        ) : (
          <Button size="sm" variant="ghost" busy={busy} onClick={end} className="text-muted-foreground">
            {sending || link.stage === 'preparing' ? 'Cancelar' : 'Encerrar link'}
          </Button>
        )}
      </div>

      <div aria-hidden className="h-px bg-line-faint" />

      {link.stage === 'preparing' && (
        <span className="flex items-center gap-2 text-[13px] leading-[18px] text-muted-foreground">
          <Spinner />
          {stages.preparing}
        </span>
      )}
      {link.stage === 'ended' && !link.last && (
        <span className="text-[13px] leading-[18px] text-muted-foreground">{stages.ended}</span>
      )}
      {link.stage === 'failed' && <Outcome title="O link acabou">{failure(link)}</Outcome>}
      {link.last && !sending && <Last link={link} />}
      {works && !sending && <Address link={link} />}
      {sending && <Sending link={link} samples={samples} />}

      {works && (
        <p className="text-xs leading-4 text-faint">
          Deixe o Shade aberto até o download acabar. Você e quem baixa veem o IP um do outro.
        </p>
      )}
    </section>
  )
}

/** The link, to copy, and whether someone opened it. */
function Address({ link }: { link: ShareLink }) {
  const { copy } = useCopy()
  async function copyLink() {
    if (await copy('link', link.url!)) toast('Link copiado. Mande para quem vai baixar.')
  }
  const opened = link.stage === 'opened'
  return (
    <div className="flex flex-col gap-3">
      <div className="flex items-center gap-2.5 rounded-[14px] border border-line-control bg-black py-2 pr-2 pl-3.5">
        <Globe aria-hidden className="size-4 flex-none text-faint" />
        <span className="selectable min-w-0 flex-1 truncate font-mono text-[13px]">{link.url}</span>
        <Button onClick={copyLink}>
          <Copy />
          Copiar link
        </Button>
      </div>
      <div className="flex items-center justify-between gap-3">
        <span className="flex min-w-0 items-center gap-2.5 text-[13px]">
          <span aria-hidden className={cn('relative size-[7px] flex-none rounded-full', opened ? 'bg-success' : 'bg-warning')}>
            <span className="absolute inset-0 animate-gv-ping rounded-full bg-inherit opacity-70 motion-reduce:hidden" />
          </span>
          {opened ? stages.opened : stages.ready}
        </span>
        {link.expires_at && <span className="flex-none text-xs text-faint">vale até {validUntil(link.expires_at)}</span>}
      </div>
    </div>
  )
}

function Sending({ link, samples }: { link: ShareLink; samples: Sample[] }) {
  const now = useNow()
  const percent = link.size ? Math.floor((link.sent / link.size) * 100) : 0
  const rate = speed(samples, now)
  return (
    <div className="flex flex-col gap-2.5">
      <span className="text-[13px] leading-[18px] text-muted-foreground">{stages.sending}</span>
      <span aria-hidden className="text-[40px] leading-[44px] font-semibold tracking-[-0.03em] tabular-nums">
        {percent}%
      </span>
      <ProgressBar percent={percent} label={stages.sending} />
      <span className="font-mono text-xs text-faint tabular-nums">
        {formatBytes(link.sent)} de {formatBytes(link.size)}
        {rate == null ? '' : ` · ${formatBytes(rate)}/s`}
      </span>
    </div>
  )
}

function Outcome({ done, title, children }: { done?: boolean; title: string; children?: ReactNode }) {
  return (
    <div className="flex items-start gap-3">
      <span
        aria-hidden
        className={cn(
          'flex size-9 flex-none animate-badge items-center justify-center rounded-full [&_svg]:size-[18px]',
          done ? 'bg-success/12 text-success inset-ring inset-ring-success/35' : 'bg-destructive/10 text-danger inset-ring inset-ring-destructive/35',
        )}
      >
        {done ? <Check strokeWidth={2.4} /> : <X strokeWidth={2.4} />}
      </span>
      <div className={cn('flex min-w-0 flex-1 flex-col gap-0.5', !children && 'self-center')}>
        <span className="text-[15px] leading-5 font-medium">{title}</span>
        {children && (
          <span className="selectable text-[13px] leading-[18px] text-muted-foreground wrap-anywhere">{children}</span>
        )}
      </div>
    </div>
  )
}

/** How the last download went, with the details a person who tests may pass on. */
function Last({ link }: { link: ShareLink }) {
  const { copy } = useCopy()
  const version = useAppState()?.version ?? ''
  const last = link.last!
  async function copyReport() {
    if (await copy('report', shareReport(link, last, version))) toast('Detalhes copiados, sem nomes nem IPs')
  }
  return (
    <div className="flex flex-col gap-3.5">
      <Outcome done={last.outcome === 'done'} title={resultTitle(last)}>
        {resultText(last, link)}
      </Outcome>
      <div className="flex items-center justify-between gap-4 rounded-[12px] bg-surface-raised/60 py-2 pr-2 pl-3.5">
        <span className="text-xs leading-4 text-faint">
          Está testando? Mande os detalhes para quem cuida do Shade. Eles não levam nomes nem IPs.
        </span>
        <Button variant="outline" size="xs" onClick={copyReport}>
          <Copy />
          Copiar detalhes
        </Button>
      </div>
    </div>
  )
}
