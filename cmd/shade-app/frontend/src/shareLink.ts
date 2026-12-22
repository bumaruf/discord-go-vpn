import type { ShareLink, ShareOutcome, ShareResult } from './api'
import { formatBytes } from './format'
import { clock } from './transfer'

/** How the last download went: said on the card, and short in the report. */
const outcomes: Record<ShareOutcome, { text: string; report: string }> = {
  done: { text: 'O arquivo chegou inteiro.', report: 'chegou inteiro' },
  cancelled: { text: 'Você cancelou o envio e encerrou o link.', report: 'cancelado por quem envia' },
  refused: { text: 'Quem estava baixando cancelou.', report: 'cancelado por quem baixa' },
  no_path: {
    text: 'Abriram o link, mas não deu para conectar direto: a sua rede ou a da outra pessoa não deixa. Em outra rede pode funcionar.',
    report: 'sem caminho direto',
  },
  dropped: { text: 'A conexão caiu no meio do download. A pessoa pode abrir o link de novo.', report: 'a conexão caiu' },
  file_changed: { text: 'O arquivo mudou neste PC. Encerre este link e gere outro.', report: 'o arquivo mudou' },
  disk: { text: 'O navegador da outra pessoa não conseguiu gravar o arquivo.', report: 'não deu para gravar' },
  too_large: {
    text: 'O navegador da outra pessoa não guarda um arquivo deste tamanho. Peça para abrir no Chrome ou no Edge de um PC.',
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

export const resultText = (r: ShareResult) => outcomes[r.outcome].text

/** What a person who tests may send on: no name, address or link in it. */
export function shareReport(link: ShareLink, r: ShareResult, version: string): string {
  const lines: [string, string][] = [
    ['Resultado', outcomes[r.outcome].report],
    ['Tamanho', formatBytes(link.size)],
  ]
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
  return `${day} às ${clock(iso)}`
}
