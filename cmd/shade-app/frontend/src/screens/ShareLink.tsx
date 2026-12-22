import { Copy, FlaskConical, Globe } from 'lucide-react'
import { useEffect, useRef, type ReactNode } from 'react'
import type { ShareLink as Link } from '../api'
import { Button } from '../components/Button'
import { cn } from '../components/cn'
import { ErrorLine } from '../components/ErrorLine'
import { ProgressBar } from '../components/ProgressBar'
import { Spinner } from '../components/Spinner'
import { toast } from '../components/toast'
import { useCopy } from '../components/useCopy'
import { useNow } from '../components/useNow'
import { formatBytes, sentence } from '../format'
import { resultText, shareReport, validUntil } from '../shareLink'
import { useAppState } from '../store'
import { speed, type Sample } from '../transfer'
import { useShareLink } from '../useShareLink'

/** Send one file to a browser by link. idle: no transfer is on the screen, so the offer to make a link fits. */
export function ShareLink({ idle }: { idle: boolean }) {
  const { link, samples, busy, error, pick, close } = useShareLink()
  const stage = link?.stage ?? 'none'

  const box = useRef<HTMLElement>(null)
  // The button just pressed goes away with its step.
  const hadFocus = useRef(false)
  useEffect(() => {
    if (hadFocus.current && document.activeElement === document.body) box.current?.focus()
  }, [stage])

  if (!link && !idle) return null
  return (
    <section
      ref={box}
      tabIndex={-1}
      aria-labelledby="share-link-title"
      onFocus={() => (hadFocus.current = true)}
      className="mt-6 flex animate-enter flex-col gap-3.5 rounded-[18px] border border-dashed border-ring/30 bg-[repeating-linear-gradient(135deg,rgb(255_255_255/0.022)_0_1px,transparent_1px_9px)] p-5 outline-none"
    >
      <div className="flex items-center gap-2.5">
        <h2 id="share-link-title" className="text-[15px] leading-5 font-medium">
          Enviar por link
        </h2>
        <span className="inline-flex h-[22px] items-center gap-1.5 rounded-md border border-dashed border-ring/45 pr-2 pl-1.5 text-xs text-ring">
          <FlaskConical aria-hidden className="size-3" />
          Experimental
        </span>
      </div>

      <p aria-live="polite" className="sr-only">
        {link && announcement(link)}
      </p>

      {!link && <Idle busy={busy} pick={pick} />}
      {link && !over(link) && <Open link={link} samples={samples} busy={busy} close={close} />}
      {link && over(link) && (
        <Row action={<Button variant="outline" size="sm" busy={busy} onClick={close}>Fechar</Button>}>
          <span title={link.name} className="truncate font-medium">
            {link.name}
          </span>
          {link.stage === 'failed' && (
            <span className="text-[13px] leading-[18px] text-danger">{sentence(link.error || 'o link caiu')}</span>
          )}
        </Row>
      )}
      {link?.last && link.stage !== 'sending' && <Last link={link} />}
      <ErrorLine>{error}</ErrorLine>
    </section>
  )
}

const over = (link: Link) => link.stage === 'failed' || link.stage === 'ended'

const stages = {
  preparing: 'Gerando o link…',
  ready: 'Esperando alguém abrir o link…',
  opened: 'Abriram o link. Falta a pessoa clicar em Baixar.',
  sending: 'Enviando para o navegador',
  ended: 'Envio cancelado e link encerrado.',
}

function announcement(link: Link): string {
  if (link.stage === 'failed') return sentence(link.error || 'o link caiu')
  if (link.stage === 'ready' && link.last) return resultText(link.last)
  return stages[link.stage]
}

function Row({ children, action }: { children: ReactNode; action?: ReactNode }) {
  return (
    <div className="flex items-center justify-between gap-4">
      <div className="flex min-w-0 flex-col gap-1">{children}</div>
      {action && <div className="flex flex-none gap-2">{action}</div>}
    </div>
  )
}

const quiet = 'text-[13px] leading-[18px] text-muted-foreground'

function Idle({ busy, pick }: { busy: boolean; pick: () => void }) {
  return (
    <Row action={<Button variant="outline" size="sm" busy={busy} onClick={pick}>Escolher um arquivo</Button>}>
      <p className={quiet}>Quem não tem o Shade abre o link no navegador e baixa o arquivo direto do seu PC.</p>
      <p className="text-xs leading-4 text-faint">
        Pode não conectar em algumas redes, e acima de 500 MB só baixa no Chrome ou no Edge de PC.
      </p>
    </Row>
  )
}

function Open({ link, samples, busy, close }: { link: Link; samples: Sample[]; busy: boolean; close: () => void }) {
  const { copy } = useCopy()
  const sending = link.stage === 'sending'
  async function copyLink() {
    if (await copy('link', link.url!)) toast('Link copiado. Mande para quem vai baixar.')
  }
  async function end() {
    await close()
    if (!sending) toast('Link encerrado')
  }
  return (
    <>
      <Row
        action={
          <Button variant="ghost" size="sm" busy={busy} onClick={end} className="text-muted-foreground">
            {sending || link.stage === 'preparing' ? 'Cancelar' : 'Encerrar link'}
          </Button>
        }
      >
        <span title={link.name} className="truncate font-medium">
          {link.name}
        </span>
        <span className="text-xs leading-4 text-faint">{formatBytes(link.size)}</span>
      </Row>

      {link.stage === 'preparing' && (
        <span className={cn(quiet, 'flex items-center gap-2')}>
          <Spinner />
          {stages.preparing}
        </span>
      )}

      {link.url && !sending && (
        <>
          <div className="flex items-center gap-2 rounded-[12px] border border-line bg-surface-inset py-1.5 pr-1.5 pl-3">
            <Globe aria-hidden className="size-[15px] flex-none text-faint" />
            <span className="selectable min-w-0 flex-1 truncate font-mono text-xs">{link.url}</span>
            <Button size="xs" onClick={copyLink}>
              <Copy />
              Copiar link
            </Button>
          </div>
          <div className="flex items-center justify-between gap-3">
            <span className="flex min-w-0 items-center gap-2.5 text-[13px]">
              <span aria-hidden className={cn('relative size-[7px] flex-none rounded-full', link.stage === 'opened' ? 'bg-success' : 'bg-warning')}>
                <span className="absolute inset-0 animate-gv-ping rounded-full bg-inherit opacity-70 motion-reduce:hidden" />
              </span>
              {stages[link.stage as 'ready' | 'opened']}
            </span>
            {link.expires_at && <span className="flex-none text-xs text-faint">vale até {validUntil(link.expires_at)}</span>}
          </div>
        </>
      )}

      {sending && <Sending link={link} samples={samples} />}

      {link.url && (
        <p className="text-xs leading-4 text-faint">
          Deixe o app aberto até o download acabar. Você e quem baixa veem o IP um do outro.
        </p>
      )}
    </>
  )
}

function Sending({ link, samples }: { link: Link; samples: Sample[] }) {
  const now = useNow()
  const percent = link.size ? Math.floor((link.sent / link.size) * 100) : 0
  const rate = speed(samples, now)
  return (
    <div className="flex flex-col gap-2.5">
      <div className="flex items-baseline justify-between gap-3">
        <span className={quiet}>{stages.sending}</span>
        <span className="text-lg leading-6 font-semibold tabular-nums">{percent}%</span>
      </div>
      <ProgressBar percent={percent} label={stages.sending} />
      <span className="font-mono text-xs text-faint tabular-nums">
        {formatBytes(link.sent)} de {formatBytes(link.size)}
        {rate == null ? '' : ` · ${formatBytes(rate)}/s`}
      </span>
    </div>
  )
}

/** How the last download went, with the details a person who tests may pass on. */
function Last({ link }: { link: Link }) {
  const { copy } = useCopy()
  const version = useAppState()?.version ?? ''
  const last = link.last!
  async function copyReport() {
    if (await copy('report', shareReport(link, last, version))) toast('Detalhes copiados, sem nomes nem IPs')
  }
  return (
    <div className="border-t border-line pt-3.5">
      <Row
        action={
          <Button variant="outline" size="xs" onClick={copyReport}>
            <Copy />
            Copiar detalhes
          </Button>
        }
      >
        <span className={cn('text-[13px] leading-[18px]', last.outcome === 'done' ? 'text-success' : 'text-foreground')}>
          {resultText(last)}
        </span>
        <span className="text-xs leading-4 text-faint">
          Está testando? Mande os detalhes para quem cuida do Shade. Eles não levam nomes nem IPs.
        </span>
      </Row>
    </div>
  )
}
