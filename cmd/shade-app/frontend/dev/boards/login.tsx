import { App } from '../../src/App'
import type { Boards } from '../board'
import { me, signedOut } from '../samples'

const outside = { state: async () => signedOut }

export default {
  form: { render: () => <App />, api: outside },
  code: {
    render: () => <App />,
    api: {
      ...outside,
      startLogin: async ({ email }) => ({ email, code: '4821', expires_at: new Date(Date.now() + 598_000).toISOString() }),
    },
    play: async (actor) => {
      await actor.fill('E-mail', me.email)
      await actor.click('Enviar link de entrada')
    },
  },
} satisfies Boards
