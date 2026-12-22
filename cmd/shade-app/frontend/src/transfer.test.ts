import { describe, expect, it } from 'vitest'
import type { Transfer } from './api'
import { transferView } from './transfer'

const MB = 1024 * 1024

function transfer(t: Partial<Transfer> = {}): Transfer {
  return { id: 't1', role: 'sender', stage: 'offered', peer: 'Caio', files: 2, bytes: 3 * MB, ...t }
}

describe('transferView', () => {
  it('shows an offered code to copy, until when it is good, and lets the sender cancel', () => {
    // No zone in the time, so it reads the same in any time zone.
    const v = transferView(transfer({ code: '4821', expires_at: '2026-12-18T14:05:00' }))
    expect(v).toMatchObject({
      title: 'Enviar 2 arquivos (3,00 MB)',
      text: 'Passe o código para quem vai receber. Vale até 14:05, uma vez só.',
      code: '4821',
      tone: 'warning',
      live: true,
      failed: false,
      actions: 'cancel',
    })
    expect(v.progress).toBeUndefined()
  })

  it('shows no code while the server has not handed one out', () => {
    expect(transferView(transfer({ code: undefined })).code).toBeUndefined()
  })

  it('asks the receiver to accept or decline what the sender offers', () => {
    const v = transferView(transfer({ role: 'receiver', stage: 'claimed', files: 1, bytes: 512 }))
    expect(v).toMatchObject({
      title: '1 arquivo (512 B) de Caio',
      text: 'Caio quer te mandar 1 arquivo (512 B).',
      actions: 'answer',
    })
    expect(v.code).toBeUndefined()
  })

  it('tells the sender it waits for the other side to accept', () => {
    expect(transferView(transfer({ stage: 'claimed', code: '4821' }))).toMatchObject({
      text: 'Caio usou o código. Esperando aceitar…',
      actions: 'cancel',
    })
  })

  it('names the other side generically when the peer is unknown', () => {
    expect(transferView(transfer({ role: 'receiver', stage: 'connecting', peer: undefined }))).toMatchObject({
      title: '2 arquivos (3,00 MB) de a outra pessoa',
      text: 'Conectando direto com o PC de a outra pessoa…',
      tone: 'warning',
      live: true,
      actions: 'cancel',
    })
  })

  it('shows the file being moved and how far along the bytes are', () => {
    const v = transferView(
      transfer({ stage: 'moving', progress: { path: 'fotos/a.jpg', file: 2, files: 3, done: 1 * MB, total: 4 * MB } }),
    )
    expect(v).toMatchObject({
      text: 'Enviando 2 de 3: fotos/a.jpg',
      tone: 'download',
      live: true,
      actions: 'cancel',
      progress: { percent: 25, bytes: '1,00 MB de 4,00 MB' },
    })
  })

  it('says, while it connects and moves, that the connection is only for this transfer', () => {
    const notice = 'A conexão com Caio abre só para esta transferência, com as salas ligadas ou não.'
    for (const role of ['sender', 'receiver'] as const) {
      expect(transferView(transfer({ role, stage: 'connecting' })).notice).toBe(notice)
      expect(transferView(transfer({ role, stage: 'moving' })).notice).toBe(notice)
      for (const stage of ['offered', 'claimed', 'done', 'failed', 'cancelled'] as const)
        expect(transferView(transfer({ role, stage })).notice).toBeUndefined()
    }
  })

  it('shows an empty bar while the first bytes have not been counted', () => {
    expect(transferView(transfer({ role: 'receiver', stage: 'moving' }))).toMatchObject({
      text: 'Recebendo…',
      progress: { percent: 0 },
    })
    expect(transferView(transfer({ role: 'receiver', stage: 'moving' })).progress?.bytes).toBeUndefined()
  })

  it('says a sent transfer is done, with a full bar, and lets it be closed', () => {
    const v = transferView(
      transfer({ stage: 'done', progress: { path: 'b.txt', file: 2, files: 2, done: 3 * MB, total: 3 * MB } }),
    )
    expect(v).toMatchObject({
      text: 'Pronto: 2 arquivos enviados para Caio.',
      tone: 'success',
      live: false,
      actions: 'dismiss',
      progress: { percent: 100 },
    })
    expect(transferView(transfer({ stage: 'done', files: 1 })).text).toBe('Pronto: 1 arquivo enviado para Caio.')
  })

  it('shows no bar on a finished transfer that never reported progress', () => {
    expect(transferView(transfer({ stage: 'done' })).progress).toBeUndefined()
  })

  it('says where a received transfer was saved and the names it got there', () => {
    const received = transfer({ role: 'receiver', stage: 'done', dir: '/home/lia/Downloads' })
    expect(transferView({ ...received, saved: ['fotos', 'a.txt'] }).text).toBe(
      'Pronto: salvo em /home/lia/Downloads (fotos, a.txt).',
    )
    expect(transferView(received).text).toBe('Pronto: salvo em /home/lia/Downloads.')
  })

  it('shows a failure in red with its reason, and lets it be closed', () => {
    expect(transferView(transfer({ stage: 'failed', error: 'a conexão caiu' }))).toMatchObject({
      text: 'a conexão caiu',
      failed: true,
      tone: 'destructive',
      live: false,
      actions: 'dismiss',
    })
    expect(transferView(transfer({ stage: 'failed' })).text).toBe('A transferência falhou.')
  })

  it('says a cancelled transfer was cancelled, and lets it be closed', () => {
    expect(transferView(transfer({ stage: 'cancelled' }))).toMatchObject({
      text: 'Transferência cancelada.',
      failed: false,
      tone: 'muted',
      live: false,
      actions: 'dismiss',
    })
  })
})
