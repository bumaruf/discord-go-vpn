import type { Transfer } from './api'
import { fileCount, formatBytes } from './format'

/** What the screen shows of a side's transfer, one step at a time. */
export type TransferView = {
  step: 'waiting' | 'answer' | 'moving' | 'done' | 'failed'
  name: string
  detail: string
  folder: boolean
  text: string
  /** Beside the text of a wait: how long it may take. */
  hint?: string
  code?: string
  /** Who wants to send, while the person decides. */
  asker?: string
  /** What the transfer opens on the network, while it does. */
  notice?: string
  /** A failure's title: how far it got. */
  title?: string
  percent?: number
  bytes?: string
  /** What the button of a finished transfer says. */
  again: string
  cancellable: boolean
}

type Around = {
  networkUp?: boolean
  /** Bytes per second, or null while it is unknown. */
  speed?: number | null
}

export function transferView(t: Transfer, around: Around = {}): TransferView {
  return {
    again: t.role === 'sender' ? 'Enviar outro' : 'Receber outro',
    cancellable: false,
    ...content(t),
    ...stepView(t, around),
  }
}

function content(t: Transfer): Pick<TransferView, 'name' | 'detail' | 'folder'> {
  const size = formatBytes(t.bytes)
  if (!t.name) return { name: fileCount(t.files), detail: size, folder: false }
  return {
    name: t.name,
    detail: t.folder ? `pasta · ${fileCount(t.files)} · ${size}` : size,
    folder: !!t.folder,
  }
}

function stepView(t: Transfer, { networkUp, speed }: Around): Pick<TransferView, 'step' | 'text'> & Partial<TransferView> {
  const sending = t.role === 'sender'
  const peer = t.peer || 'a outra pessoa'
  const peerPC = t.peer ? `o PC de ${t.peer}` : 'o PC da outra pessoa'
  const onPeerPC = t.peer ? `no PC de ${t.peer}` : 'no PC da outra pessoa'
  const notice = `A conexão com ${peer} abre só para esta transferência, com as salas ligadas ou não.`
  const p = t.progress
  const percent = p && p.total > 0 ? Math.floor((p.done / p.total) * 100) : undefined

  switch (t.stage) {
    case 'starting':
      if (!networkUp)
        return { step: 'waiting', text: 'Ligando a rede das salas…', hint: 'até 30 segundos', cancellable: true }
      return { step: 'waiting', text: sending ? 'Gerando o código…' : 'Procurando o código…', cancellable: true }
    case 'offered':
      return {
        step: 'waiting',
        text: 'Esperando digitarem o código no outro PC…',
        hint: t.expires_at && `vale até ${clock(t.expires_at)}, uma vez só`,
        code: t.code,
        cancellable: true,
      }
    case 'claimed':
      if (!sending) return { step: 'answer', text: `${peer} quer te mandar`, asker: peer }
      return { step: 'waiting', text: `${t.peer || 'A outra pessoa'} digitou o código. Esperando aceitar…`, cancellable: true }
    case 'connecting':
    case 'moving':
      if (t.stage === 'connecting' || !p)
        return { step: 'waiting', text: `Conectando direto com ${peerPC}…`, notice, cancellable: true }
      return {
        step: 'moving',
        text: sending ? `Enviando para ${peerPC}` : `Recebendo d${peerPC}`,
        percent,
        bytes: `${formatBytes(p.done)} de ${formatBytes(p.total)}${speed == null ? '' : ` · ${formatBytes(speed)}/s`}`,
        notice,
        cancellable: true,
      }
    case 'done':
      return { step: 'done', text: sending ? `${arrived(t)} ${onPeerPC}.` : savedText(t) }
    case 'failed':
      return {
        step: 'failed',
        title: percent === undefined ? 'A transferência não começou' : `Parou em ${percent}%`,
        text: sentence(t.error || 'a transferência falhou'),
        percent,
      }
    case 'cancelled':
      return { step: 'failed', title: 'Transferência cancelada', text: '' }
  }
}

function arrived(t: Transfer): string {
  if (t.name) return `${t.name} chegou`
  return `${fileCount(t.files)} ${t.files === 1 ? 'chegou' : 'chegaram'}`
}

/** The folder without the way to it: Downloads/Shade, with the system's own slash. */
function savedText(t: Transfer): string {
  const dir = t.dir ?? ''
  const slash = dir.includes('\\') ? '\\' : '/'
  const folder = dir.split(slash).slice(-2).join(slash)
  const saved = t.saved ?? []
  if (saved.length > 1) return `${saved.length} itens salvos em ${folder}`
  return `Salvo em ${[folder, ...saved].join(slash)}`
}

/** An error as a sentence: the Go side writes it to go after others. */
export function sentence(text: string): string {
  const started = text.charAt(0).toUpperCase() + text.slice(1)
  return /[.!?…]$/.test(started) ? started : `${started}.`
}

function clock(iso: string): string {
  return new Date(iso).toLocaleTimeString('pt-BR', { hour: '2-digit', minute: '2-digit' })
}

/** The transfer a side is on; one that was cancelled leaves it free. */
export function sideTransfer(list: Transfer[], role: Transfer['role']): Transfer | undefined {
  return list.find((t) => t.role === role && t.stage !== 'cancelled')
}

/** How many bytes were done when. */
export type Sample = { at: number; done: number }

const speedWindowMs = 3000
const leastSpeedMs = 1000

/** Adds a sample, dropping those speed no longer looks at: it starts from the last one before its window. */
export function withSample(samples: Sample[], sample: Sample): Sample[] {
  const kept = samples.filter((_, i) => i === samples.length - 1 || samples[i + 1].at > sample.at - 2 * speedWindowMs)
  return [...kept, sample]
}

/** Bytes per second over the last seconds, so uneven bursts read as one speed; null too early to say. */
export function speed(samples: Sample[], now: number): number | null {
  const past = samples.filter((s) => s.at <= now)
  const start = past.filter((s) => s.at <= now - speedWindowMs).at(-1) ?? past[0]
  if (!start || now - start.at < leastSpeedMs) return null
  return ((past[past.length - 1].done - start.done) * 1000) / Math.min(now - start.at, speedWindowMs)
}
