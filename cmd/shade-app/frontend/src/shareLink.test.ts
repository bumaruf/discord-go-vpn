import { describe, expect, it } from 'vitest'
import type { ShareLink, ShareResult } from './api'
import { contentText, resultText, shareReport, speed, validUntil, withSample, type Sample } from './shareLink'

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

it('says that a download barely moved and that the link still works', () => {
  const stalled: ShareResult = { ...done, outcome: 'stalled', bytes: 2 * MB, seconds: 400 }
  expect(resultText(stalled, link)).toContain('O link continua valendo')
  expect(shareReport(link, stalled, 'v2.0.0')).toContain('Resultado: o download quase não avançava\nTamanho: 100 MB\nEnviado: 2,00 MB')
})

it('says until when a link works', () => {
  const now = new Date('2026-12-22T18:00:00')
  expect(validUntil('2026-12-22T23:10:00', now)).toBe('hoje às 23:10')
  expect(validUntil('2026-12-23T17:59:00', now)).toBe('amanhã às 17:59')
})

it('says what is in a .zip', () => {
  const zip = { ...link, name: 'fotos.zip', files: 312 }
  expect(contentText(link)).toBe('100 MB')
  expect(contentText(zip)).toBe('.zip com 312 arquivos · 100 MB')
  expect(shareReport(zip, done, 'v2.0.0')).toContain('Conteúdo: .zip com 312 arquivos')
})

it('names on the screen, and only there, the file of a .zip that changed', () => {
  const zip = { ...link, name: 'fotos.zip', files: 312 }
  const changed: ShareResult = { ...done, outcome: 'file_changed', changed: 'fotos/Lia/praia.jpg' }
  expect(resultText(changed, zip)).toMatch(/^fotos\/Lia\/praia\.jpg não é mais o mesmo/)
  expect(shareReport(zip, changed, 'v2.0.0')).not.toMatch(/Lia|praia|fotos/)
})

describe('speed', () => {
  // Bursts of 1 MB and 3 MB every 200 ms: 10 MB/s.
  const bursts = (count: number): Sample[] => {
    let samples: Sample[] = []
    for (let i = 0, sent = 0; i < count; i++, sent += (i % 2 ? 1 : 3) * MB) samples = withSample(samples, { at: i * 200, sent })
    return samples
  }

  it('is even over uneven bursts', () => {
    for (const at of [4000, 5000, 6000]) expect(speed(bursts(at / 200 + 1), at)! / MB).toBeCloseTo(10, 0)
  })

  it('waits for a second of progress before saying anything', () => {
    expect(speed([], 1000)).toBeNull()
    expect(speed(bursts(4), 600)).toBeNull()
  })

  it('falls to zero when the bytes stop', () => {
    const samples = bursts(26)
    expect(speed(samples, 6500)! / MB).toBeLessThan(8)
    expect(speed(samples, 9000)).toBe(0)
  })

  it('goes on after a long pause', () => {
    const resumed = withSample(bursts(26), { at: 25_000, sent: 53 * MB })
    expect(speed(resumed, 25_000)).toBeGreaterThan(0)
  })
})
