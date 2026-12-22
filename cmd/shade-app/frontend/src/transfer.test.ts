import { describe, expect, it } from 'vitest'
import type { Transfer } from './api'
import { sideTransfer, speed, transferView, withSample, type Sample } from './transfer'

const MB = 1024 * 1024

function sent(t: Partial<Transfer> = {}): Transfer {
  return { id: 't1', role: 'sender', stage: 'offered', peer: 'Lia', name: 'fotos', folder: true, files: 312, bytes: 1434 * MB, ...t }
}
function received(t: Partial<Transfer> = {}): Transfer {
  return { id: 't2', role: 'receiver', stage: 'claimed', peer: 'Lia', files: 1, bytes: 850 * MB, ...t }
}
const progress = (done: number, total: number) => ({ done, total })

describe('what a transfer carries', () => {
  it('is what the sender dropped', () => {
    expect(transferView(sent())).toMatchObject({ name: 'fotos', detail: 'pasta · 312 arquivos · 1,40 GB', folder: true })
    expect(transferView(sent({ name: 'trailer.mp4', folder: false, files: 1, bytes: 850 * MB }))).toMatchObject({
      name: 'trailer.mp4',
      detail: '850 MB',
      folder: false,
    })
    expect(transferView(sent({ name: undefined, folder: false, files: 5, bytes: 3 * MB }))).toMatchObject({
      name: '5 arquivos',
      detail: '3,00 MB',
    })
  })

  it('has no name for the receiver until it begins', () => {
    expect(transferView(received())).toMatchObject({ name: '1 arquivo', detail: '850 MB', asker: 'Lia' })
    const begun = received({ stage: 'moving', name: 'trailer.mp4', progress: progress(1, 2) })
    expect(transferView(begun)).toMatchObject({ name: 'trailer.mp4', detail: '850 MB' })
    expect(transferView(begun).asker).toBeUndefined()
  })
})

describe('the step of a transfer', () => {
  it('waits for the room interface, then for the code, before there is an offer', () => {
    const starting = sent({ stage: 'starting', peer: undefined })
    expect(transferView(starting, { networkUp: false })).toMatchObject({
      step: 'waiting',
      text: 'Ligando a rede das salas…',
      hint: 'até 30 segundos',
      cancellable: true,
    })
    expect(transferView(starting, { networkUp: true })).toMatchObject({ step: 'waiting', text: 'Gerando o código…' })
    expect(transferView(received({ stage: 'starting', files: 0, bytes: 0 }), { networkUp: true }).text).toBe('Procurando o código…')
  })

  it('shows the code and until when it is good', () => {
    // No zone in the time, so it reads the same in any time zone.
    expect(transferView(sent({ code: '4827', expires_at: '2026-12-18T14:05:00', peer: undefined }))).toMatchObject({
      step: 'waiting',
      code: '4827',
      text: 'Esperando digitarem o código no outro PC…',
      hint: 'vale até 14:05, uma vez só',
      cancellable: true,
    })
  })

  it('says who typed the code, without presuming a gender', () => {
    const v = transferView(sent({ stage: 'claimed' }))
    expect(v).toMatchObject({ step: 'waiting', text: 'Lia digitou o código. Esperando aceitar…', cancellable: true })
    expect(v.code).toBeUndefined()
  })

  it('asks the receiver', () => {
    expect(transferView(received())).toMatchObject({ step: 'answer', asker: 'Lia', cancellable: false })
  })

  it.each([sent, received])('connects from the accept to the first byte', (side) => {
    for (const stage of ['connecting', 'moving'] as const)
      expect(transferView(side({ stage }))).toMatchObject({
        step: 'waiting',
        text: 'Conectando direto com o PC de Lia…',
        notice: 'A conexão com Lia abre só para esta transferência, com as salas ligadas ou não.',
        cancellable: true,
      })
  })

  it('moves, with the percent, the bytes and the speed', () => {
    const moving = sent({ stage: 'moving', progress: progress(870 * MB, 1434 * MB) })
    expect(transferView(moving, { speed: 48 * MB })).toMatchObject({
      step: 'moving',
      text: 'Enviando para o PC de Lia',
      percent: 60,
      bytes: '870 MB de 1,40 GB · 48,0 MB/s',
      notice: 'A conexão com Lia abre só para esta transferência, com as salas ligadas ou não.',
      cancellable: true,
    })
    expect(transferView(moving).bytes).toBe('870 MB de 1,40 GB')
    expect(transferView(received({ stage: 'moving', progress: progress(1, 2) })).text).toBe('Recebendo do PC de Lia')
  })

  it('reaches 100% only with every byte', () => {
    expect(transferView(sent({ stage: 'moving', progress: progress(999, 1000) })).percent).toBe(99)
    expect(transferView(sent({ stage: 'moving', progress: progress(1000, 1000) })).percent).toBe(100)
  })

  it('is done on the other PC, or in the folder it was saved to', () => {
    expect(transferView(sent({ stage: 'done' }))).toMatchObject({
      step: 'done',
      text: 'fotos chegou no PC de Lia.',
      again: 'Enviar outro',
      cancellable: false,
    })
    expect(transferView(sent({ stage: 'done', name: undefined, files: 5 })).text).toBe('5 arquivos chegaram no PC de Lia.')

    const done = received({ stage: 'done', dir: '/home/rafa/Downloads/Shade' })
    expect(transferView({ ...done, saved: ['fotos (1)'] })).toMatchObject({
      step: 'done',
      text: 'Salvo em Downloads/Shade/fotos (1)',
      again: 'Receber outro',
    })
    expect(transferView({ ...done, saved: ['a.txt', 'b.txt'] }).text).toBe('2 itens salvos em Downloads/Shade')
    expect(transferView({ ...done, dir: 'C:\\Users\\rafa\\Downloads\\Shade', saved: ['a.txt'] }).text).toBe(
      'Salvo em Downloads\\Shade\\a.txt',
    )
  })

  it('says where it stopped and the real reason', () => {
    const stopped = sent({ stage: 'failed', error: 'a transferência ficou parada tempo demais', progress: progress(62, 100) })
    expect(transferView(stopped)).toMatchObject({
      step: 'failed',
      title: 'Parou em 62%',
      text: 'A transferência ficou parada tempo demais.',
      percent: 62,
      cancellable: false,
    })
  })

  it('says it never began when nothing moved', () => {
    const v = transferView(sent({ stage: 'failed', error: 'quem ia receber recusou ou desistiu. Gere outro código' }))
    expect(v).toMatchObject({ title: 'A transferência não começou', text: 'Quem ia receber recusou ou desistiu. Gere outro código.' })
    expect(v.percent).toBeUndefined()
    expect(transferView(sent({ stage: 'failed' })).text).toBe('A transferência falhou.')
  })

  it('names the other side generically when the peer is unknown', () => {
    expect(transferView(received({ peer: undefined }))).toMatchObject({ text: 'A outra pessoa quer te mandar', asker: '' })
    expect(transferView(received({ stage: 'connecting', peer: undefined })).text).toBe('Conectando direto com o PC da outra pessoa…')
  })
})

describe('sideTransfer', () => {
  it('is the one of that side, which a cancelled transfer leaves free', () => {
    const list = [sent({ stage: 'cancelled' }), received()]
    expect(sideTransfer(list, 'receiver')?.id).toBe('t2')
    expect(sideTransfer(list, 'sender')).toBeUndefined()
  })
})

describe('speed', () => {
  // Bursts of 1 MB and 3 MB every 200 ms: 10 MB/s.
  const bursts = (count: number): Sample[] => {
    let samples: Sample[] = []
    for (let i = 0, done = 0; i < count; i++, done += (i % 2 ? 1 : 3) * MB) samples = withSample(samples, { at: i * 200, done })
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
    const resumed = withSample(bursts(26), { at: 25_000, done: 53 * MB })
    expect(speed(resumed, 25_000)).toBeGreaterThan(0)
  })
})
