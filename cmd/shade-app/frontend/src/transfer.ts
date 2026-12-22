import type { Transfer, TransferStage } from './api'
import type { Tone } from './components/ui'
import { fileCount, formatBytes } from './format'

/** What a transfer's card shows: its texts, its dot, the code to pass on, the bar and its buttons. */
export type TransferView = {
  title: string
  text: string
  /** What the transfer opens on the network, while it does. */
  notice?: string
  failed: boolean
  tone: Tone
  live: boolean
  code?: string
  progress?: { percent: number; bytes?: string }
  /** answer: decline or accept; cancel; dismiss: close a finished one. */
  actions: 'answer' | 'cancel' | 'dismiss'
}

const tones: Record<TransferStage, Tone> = {
  offered: 'warning',
  claimed: 'warning',
  connecting: 'warning',
  moving: 'download',
  done: 'success',
  failed: 'destructive',
  cancelled: 'muted',
}

export function transferView(t: Transfer): TransferView {
  const sending = t.role === 'sender'
  const peer = t.peer || 'a outra pessoa'
  const ended = t.stage === 'done' || t.stage === 'failed' || t.stage === 'cancelled'
  const size = `${fileCount(t.files)} (${formatBytes(t.bytes)})`

  return {
    title: sending ? `Enviar ${size}` : `${size} de ${peer}`,
    text: stageText(t, sending, peer, size),
    notice:
      t.stage === 'connecting' || t.stage === 'moving'
        ? `A conexão com ${peer} abre só para esta transferência, com as salas ligadas ou não.`
        : undefined,
    failed: t.stage === 'failed',
    tone: tones[t.stage],
    live: !ended,
    code: t.stage === 'offered' ? t.code || undefined : undefined,
    progress: progress(t),
    actions: t.stage === 'claimed' && !sending ? 'answer' : ended ? 'dismiss' : 'cancel',
  }
}

function stageText(t: Transfer, sending: boolean, peer: string, size: string): string {
  switch (t.stage) {
    case 'offered':
      return `Passe o código para quem vai receber. Vale até ${clock(t.expires_at)}, uma vez só.`
    case 'claimed':
      return sending ? `${peer} usou o código. Esperando aceitar…` : `${peer} quer te mandar ${size}.`
    case 'connecting':
      return `Conectando direto com o PC de ${peer}…`
    case 'moving':
      if (t.progress)
        return `${sending ? 'Enviando' : 'Recebendo'} ${t.progress.file} de ${t.progress.files}: ${t.progress.path}`
      return sending ? 'Enviando…' : 'Recebendo…'
    case 'done':
      return sending
        ? `Pronto: ${fileCount(t.files)} ${t.files === 1 ? 'enviado' : 'enviados'} para ${peer}.`
        : `Pronto: salvo em ${t.dir ?? ''}${t.saved?.length ? ` (${t.saved.join(', ')})` : ''}.`
    case 'failed':
      return t.error ?? 'A transferência falhou.'
    case 'cancelled':
      return 'Transferência cancelada.'
  }
}

/** The bar shows while bytes move, and stays full on a finished transfer that reported them. */
function progress(t: Transfer): TransferView['progress'] {
  if (t.stage !== 'moving' && !(t.stage === 'done' && t.progress)) return undefined
  const p = t.progress
  const fraction = p && p.total > 0 ? p.done / p.total : t.stage === 'done' ? 1 : 0
  return {
    percent: Math.round(fraction * 100),
    bytes: p ? `${formatBytes(p.done)} de ${formatBytes(p.total)}` : undefined,
  }
}

function clock(iso?: string): string {
  if (!iso) return ''
  return new Date(iso).toLocaleTimeString('pt-BR', { hour: '2-digit', minute: '2-digit' })
}
