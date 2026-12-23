import type { ShareLink, ShareResult } from '../../src/api'
import { App } from '../../src/App'
import type { Actor } from '../actor'
import type { Board, Boards } from '../board'

const MB = 1024 * 1024
const reopenedScreen = async () => JSON.stringify({ name: 'transfers' })

const link: ShareLink = {
  stage: 'ready',
  url: 'https://shade.bumaruf.dev/share#q8Jm0bq1yXv3sQ0mXc2R7w.AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8',
  // No zone in the time, so it reads the same in any time zone.
  expires_at: '2026-12-23T18:14:00',
  name: 'trailer-final.mp4',
  size: 850 * MB,
  sent: 0,
}
const folder: ShareLink = { ...link, name: 'fotos-da-viagem.zip', size: 1434 * MB, files: 312 }
const done: ShareResult = {
  outcome: 'done', bytes: link.size, seconds: 38, connection: 'internet_ipv4', browser: 'Chrome 143, Windows', public_address: true, system: 'linux',
}

function board(current: ShareLink | null, more: Partial<Board> = {}): Board {
  return {
    render: () => <App />,
    ...more,
    api: { reopenedScreen, currentShareLink: async () => current, ...more.api },
  }
}

/** Two seconds of progress, so the speed shows. */
async function send(actor: Actor, link: ShareLink) {
  for (let i = 10; i >= 0; i--) {
    actor.emit('share_link', { ...link, stage: 'sending', sent: link.size * 0.42 - (i / 5) * 22 * MB })
    if (i > 0) await new Promise((resolve) => setTimeout(resolve, 200))
  }
}

export default {
  idle: board(null),
  collecting: board(null, {
    api: { pickFiles: async () => ['/home/rafa/fotos-da-viagem'], startShareLink: () => new Promise(() => {}) },
    play: (actor) => actor.click('Escolher arquivos'),
  }),
  preparing: board({ ...link, stage: 'preparing', url: undefined, expires_at: undefined }),
  ready: board(link),
  folder: board(folder),
  opened: board({ ...folder, stage: 'opened' }),
  sending: board({ ...folder, stage: 'sending' }, { play: (actor) => send(actor, folder) }),
  done: board({ ...folder, last: { ...done, bytes: folder.size } }),
  'no-path': board({ ...link, last: { ...done, outcome: 'no_path', bytes: 0, seconds: 0, connection: undefined, browser: undefined } }),
  dropped: board({ ...link, last: { ...done, outcome: 'dropped', bytes: 300 * MB } }),
  stalled: board({ ...link, last: { ...done, outcome: 'stalled', bytes: 2 * MB, seconds: 400 } }),
  changed: board({ ...folder, last: { ...done, outcome: 'file_changed', bytes: 300 * MB, changed: 'fotos-da-viagem/praia/IMG_0412.jpg' } }),
  cancelled: board({ ...link, stage: 'ended', url: undefined, last: { ...done, outcome: 'cancelled', bytes: 300 * MB } }),
  'too-large': board({ ...link, last: { ...done, outcome: 'too_large', bytes: 0, seconds: 0, browser: 'Firefox 146, Linux' } }),
  failed: board({ ...link, stage: 'failed', url: undefined, error: 'este link não vale mais; gere outro' }),
  refused: board(null, {
    api: {
      pickFiles: async () => ['/home/rafa/fotos'],
      startShareLink: () => Promise.reject(new Error('não consegui ler IMG_0412.jpg: permissão negada')),
    },
    play: (actor) => actor.click('Escolher arquivos'),
  }),
} satisfies Boards
