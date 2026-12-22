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
const done: ShareResult = {
  outcome: 'done', bytes: link.size, seconds: 38, connection: 'internet_ipv4', browser: 'Chrome 143, Windows', public_address: true, system: 'linux',
}

// The block sits under the drop zone, below the fold of a small window.
const down = async () => document.querySelector('[aria-labelledby="share-link-title"]')?.scrollIntoView({ block: 'end' })

function board(current: ShareLink | null, more: Partial<Board> = {}): Board {
  return {
    render: () => <App />,
    ...more,
    api: { reopenedScreen, currentShareLink: async () => current, ...more.api },
    play: async (actor) => {
      await new Promise((resolve) => setTimeout(resolve, 100))
      await more.play?.(actor)
      await down()
    },
  }
}

/** Two seconds of progress, so the speed shows. */
async function send(actor: Actor) {
  for (let i = 10; i >= 0; i--) {
    actor.emit('share_link', { ...link, stage: 'sending', sent: link.size * 0.42 - (i / 5) * 22 * MB })
    if (i > 0) await new Promise((resolve) => setTimeout(resolve, 200))
  }
}

export default {
  idle: board(null),
  preparing: board({ ...link, stage: 'preparing', url: undefined, expires_at: undefined }),
  ready: board(link),
  opened: board({ ...link, stage: 'opened' }),
  sending: board({ ...link, stage: 'sending' }, { play: send }),
  done: board({ ...link, last: done }),
  'no-path': board({ ...link, last: { ...done, outcome: 'no_path', bytes: 0, seconds: 0, connection: undefined, browser: undefined } }),
  dropped: board({ ...link, last: { ...done, outcome: 'dropped', bytes: 300 * MB } }),
  cancelled: board({ ...link, stage: 'ended', url: undefined, last: { ...done, outcome: 'cancelled', bytes: 300 * MB } }),
  'too-large': board({ ...link, last: { ...done, outcome: 'too_large', bytes: 0, seconds: 0, browser: 'Firefox 146, Linux' } }),
  failed: board({ ...link, stage: 'failed', url: undefined, error: 'este link não vale mais; gere outro' }),
  refused: board(null, {
    api: {
      pickFile: async () => '/home/rafa/fotos',
      startShareLink: () => Promise.reject(new Error('por link vai um arquivo só: para pastas, use o código')),
    },
    play: (actor) => actor.click('Escolher um arquivo'),
  }),
} satisfies Boards
