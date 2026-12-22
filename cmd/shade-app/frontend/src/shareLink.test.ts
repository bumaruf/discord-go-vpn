import { expect, it } from 'vitest'
import type { ShareLink, ShareResult } from './api'
import { shareReport, validUntil } from './shareLink'

const MB = 1024 * 1024
const link: ShareLink = {
  stage: 'ready',
  url: 'https://shade.bumaruf.dev/share#q8Jm0bq1yXv3sQ0mXc2R7w.AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8',
  name: 'contrato da Lia.pdf',
  size: 100 * MB,
  sent: 0,
}
const done: ShareResult = {
  outcome: 'done', bytes: 100 * MB, seconds: 4, connection: 'internet_ipv4', browser: 'Chrome 143, Windows', public_address: true, system: 'linux',
}

it('reports a download with nothing of who or what', () => {
  expect(shareReport(link, done, 'v2.0.0')).toBe(
    [
      'Shade, envio por link (experimental), quem envia',
      'Resultado: chegou inteiro',
      'Tamanho: 100 MB',
      'Velocidade média: 25,0 MB/s',
      'Conexão: internet, IPv4',
      'Endereço público: encontrado',
      'Navegador: Chrome 143, Windows',
      'App: v2.0.0, Linux',
    ].join('\n'),
  )
})

it('reports a visit that never connected', () => {
  const report = shareReport(link, { outcome: 'no_path', bytes: 0, seconds: 0, public_address: false, system: 'windows' }, 'v2.0.0')
  expect(report).toContain('Resultado: sem caminho direto')
  expect(report).toContain('Conexão: nenhuma\nEndereço público: não encontrado\nApp: v2.0.0, Windows')
  expect(report).not.toContain('Velocidade')
})

it('says until when a link works', () => {
  const now = new Date('2026-12-22T18:00:00')
  expect(validUntil('2026-12-22T23:10:00', now)).toBe('hoje às 23:10')
  expect(validUntil('2026-12-23T17:59:00', now)).toBe('amanhã às 17:59')
})
