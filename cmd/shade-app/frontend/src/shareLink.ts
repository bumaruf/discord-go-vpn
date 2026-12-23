import type { ShareLink, ShareOutcome, ShareResult } from './api'
import { fileCount, formatBytes } from './format'

/** How the last download went: said on the screen, and short in the report. */
const outcomes: Record<ShareOutcome, { title: string; text: string; report: string }> = {
  done: { title: 'Chegou inteiro', text: 'O link continua valendo até você encerrar.', report: 'chegou inteiro' },
  cancelled: { title: 'Envio cancelado', text: 'O link foi encerrado.', report: 'cancelado por quem envia' },
  refused: {
    title: 'Download cancelado',
    text: 'Quem estava baixando cancelou. O link continua valendo.',
    report: 'cancelado por quem baixa',
  },
  no_path: {
    title: 'Não deu para conectar direto',
    text: 'Abriram o link, mas a sua rede ou a da outra pessoa não deixa. Em outra rede pode funcionar.',
    report: 'sem caminho direto',
  },
  dropped: {
    title: 'A conexão caiu no meio do download',
    text: 'A pessoa pode abrir o link de novo. O download recomeça do início.',
    report: 'a conexão caiu',
  },
  stalled: {
    title: 'O download quase não avançava',
    text: 'Quase nada chegou à outra pessoa por alguns minutos, e o Shade parou o envio. O link continua valendo, e ela pode tentar de novo.',
    report: 'o download quase não avançava',
  },
  file_changed: {
    title: 'O arquivo mudou',
    text: 'Ele não é mais o mesmo neste PC. Encerre este link e gere outro.',
    report: 'o arquivo mudou',
  },
  disk: {
    title: 'Não deu para gravar',
    text: 'O navegador da outra pessoa não conseguiu gravar o arquivo.',
    report: 'não deu para gravar',
  },
  too_large: {
    title: 'Grande demais para o navegador',
    text: 'Peça para a pessoa abrir o link no Chrome ou no Edge de um PC.',
    report: 'grande demais para o navegador',
  },
}

const connections: Record<NonNullable<ShareResult['connection']>, string> = {
  lan_ipv4: 'rede local, IPv4',
  lan_ipv6: 'rede local, IPv6',
  internet_ipv4: 'internet, IPv4',
  internet_ipv6: 'internet, IPv6',
}

const systems: Record<string, string> = { linux: 'Linux', windows: 'Windows' }

export const resultTitle = (r: ShareResult) => outcomes[r.outcome].title

export const resultText = (r: ShareResult, link: ShareLink) =>
  link.files && r.changed
    ? `${r.changed} não é mais o mesmo neste PC. Encerre este link e gere outro.`
    : outcomes[r.outcome].text

/** Under the name: "1,40 GB", or what is in the .zip too. */
export const contentText = (link: ShareLink) =>
  [link.files && `.zip com ${fileCount(link.files)}`, formatBytes(link.size)].filter(Boolean).join(' · ')

/** What a person who tests may send on: no name, address or link in it. */
export function shareReport(link: ShareLink, r: ShareResult, version: string): string {
  const lines: [string, string][] = [
    ['Resultado', outcomes[r.outcome].report],
    ['Tamanho', formatBytes(link.size)],
  ]
  if (link.files) lines.push(['Conteúdo', `.zip com ${fileCount(link.files)}`])
  if (r.bytes > 0 && r.bytes < link.size) lines.push(['Enviado', formatBytes(r.bytes)])
  if (r.bytes > 0 && r.seconds > 0) lines.push(['Velocidade média', `${formatBytes(r.bytes / r.seconds)}/s`])
  lines.push(
    ['Conexão', r.connection ? connections[r.connection] : 'nenhuma'],
    ['Endereço público', r.public_address ? 'encontrado' : 'não encontrado'],
  )
  if (r.browser) lines.push(['Navegador', r.browser])
  lines.push(['App', `${version}, ${systems[r.system] ?? r.system}`])
  return ['Shade, envio por link (experimental), quem envia', ...lines.map(([name, value]) => `${name}: ${value}`)].join('\n')
}

/** "hoje às 18:20" or "amanhã às 18:20": a link lasts a day at most. */
export function validUntil(iso: string, now = new Date()): string {
  const day = new Date(iso).toDateString() === now.toDateString() ? 'hoje' : 'amanhã'
  return `${day} às ${new Date(iso).toLocaleTimeString('pt-BR', { hour: '2-digit', minute: '2-digit' })}`
}

/** How many bytes were sent when. */
export type Sample = { at: number; sent: number }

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
  return ((past[past.length - 1].sent - start.sent) * 1000) / Math.min(now - start.at, speedWindowMs)
}
