import type { Transfer } from '../../src/api'
import { App } from '../../src/App'
import type { Actor } from '../actor'
import type { Board, Boards } from '../board'
import { signedIn } from '../samples'

const MB = 1024 * 1024
const reopenedScreen = async () => JSON.stringify({ name: 'transfers' })

const folder: Transfer = {
  id: 't1', role: 'sender', stage: 'offered', name: 'fotos-da-viagem', folder: true, files: 312, bytes: 1434 * MB,
}
const video: Transfer = { id: 't2', role: 'receiver', stage: 'claimed', peer: 'Lia', files: 1, bytes: 850 * MB }
const file = (t: Transfer, share: number) => ({ path: 'IMG_0412.jpg', file: 1, files: t.files, done: t.bytes * share, total: t.bytes })

/** A side's transfer, as Go answers when the screen opens. */
function board(t: Transfer | null, more: Partial<Board> = {}): Board {
  return {
    render: () => <App />,
    ...more,
    api: { reopenedScreen, transfers: async () => (t ? [t] : []), ...more.api },
    play: async (actor) => {
      if (t?.role === 'receiver') await actor.click('Receber')
      await more.play?.(actor)
    },
  }
}

/** Two seconds of progress, so the speed shows. */
async function move(actor: Actor, t: Transfer, to: number, perSecond: number) {
  for (let i = 10; i >= 0; i--) {
    const done = to * t.bytes - (i / 5) * perSecond
    actor.emit('transfers', [{ ...t, progress: { ...file(t, to), done } }])
    if (i > 0) await new Promise((resolve) => setTimeout(resolve, 200))
  }
}

const sent = { ...folder, peer: 'Lia' }
const received: Transfer = { ...video, name: 'trailer-final.mp4', dir: '/home/rafa/Downloads/Shade' }
const network = (state: 'connecting' | 'no_service' | 'unavailable') => ({
  state: async () => ({ ...signedIn, network: { state } }),
})
const receiveTab = (actor: Actor) => actor.click('Receber')

export default {
  idle: board(null),
  // No zone in the time, so it reads the same in any time zone.
  code: board({ ...folder, code: '4827', expires_at: '2026-12-21T20:14:00' }),
  starting: board({ ...folder, stage: 'starting' }, { api: network('connecting') }),
  claimed: board({ ...sent, stage: 'claimed' }),
  connecting: board({ ...sent, stage: 'connecting' }),
  sending: board({ ...sent, stage: 'moving' }, { play: (actor) => move(actor, { ...sent, stage: 'moving' }, 0.625, 48 * MB) }),
  sent: board({ ...sent, stage: 'done' }),
  failed: board({
    ...sent, stage: 'failed', progress: file(sent, 0.625), error: 'a transferência ficou parada tempo demais e foi cancelada',
  }),
  declined: board({
    ...sent, stage: 'failed', error: 'quem ia receber recusou ou desistiu. Gere outro código para tentar de novo',
  }),
  'file-gone': board(
    { ...sent, stage: 'failed', progress: file(sent, 0.625), error: 'a transferência ficou parada tempo demais e foi cancelada' },
    {
      api: { resendFiles: () => Promise.reject(new Error('não encontrei fotos-da-viagem/IMG_0412.jpg neste PC')) },
      play: (actor) => actor.click('Gerar outro código'),
    },
  ),
  'receive-failed': board({
    ...received, stage: 'failed', progress: file(received, 0.4), error: 'a conexão com o outro PC caiu',
  }),
  receive: board(null, { play: receiveTab }),
  'receive-starting': board(null, {
    api: { ...network('connecting'), claimTransfer: () => new Promise(() => {}) },
    play: async (actor) => {
      await receiveTab(actor)
      await actor.fill('Código de 4 dígitos', '4827')
      await actor.click('Continuar')
      actor.emit('transfers', [{ ...video, stage: 'starting' }])
    },
  }),
  'receive-refused': board(null, {
    api: { claimTransfer: () => Promise.reject(new Error('código inválido ou expirado')) },
    play: async (actor) => {
      await receiveTab(actor)
      await actor.fill('Código de 4 dígitos', '4827')
      await actor.click('Continuar')
    },
  }),
  asked: board(video),
  receiving: board({ ...received, stage: 'moving' }, { play: (actor) => move(actor, { ...received, stage: 'moving' }, 0.4, 61 * MB) }),
  received: board({ ...received, stage: 'done', saved: ['trailer-final.mp4'] }),
  'no-service': board(null, { api: network('no_service') }),
  unavailable: board(null, { api: network('unavailable') }),
} satisfies Boards
