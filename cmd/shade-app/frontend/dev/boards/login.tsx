import { App } from '../../src/App'
import type { LoginForm } from '../../src/api'
import type { Actor } from '../actor'
import type { Api, Board, Boards } from '../board'
import { me, signedOut } from '../samples'

const waitingFor = (seconds: number) => async (form: LoginForm) => ({
  email: form.email,
  code: '4821',
  expires_at: new Date(Date.now() + seconds * 1000).toISOString(),
})

const outside: Partial<Api> = { state: async () => signedOut, startLogin: waitingFor(598), cancelLogin: async () => {} }

const withLink: Partial<Api> = {
  ...outside,
  takeLink: async () => ({ kind: 'signup', code: 'K7Q4MXR2', server: signedOut.default_server }),
  signupLink: async () => ({ label: 'Turma do Valheim' }),
}

const refuse = (reason: string) => async () => Promise.reject(new Error(reason))

const board = (api: Partial<Api>, play?: Board['play']): Board => ({ render: () => <App />, api, play })

const ask = async (actor: Actor, email = me.email) => {
  await actor.fill('E-mail', email)
  await actor.click('Enviar link de entrada')
}

export default {
  signin: board(outside),
  signup: board(withLink),
  v1: board({ ...outside, state: async () => ({ ...signedOut, saved_connection_token: true }) }),
  code: board(outside, ask),
  'bad-email': board(outside, (actor) => ask(actor, 'rafa.exemplo.com')),
  'signup-bad-email': board(withLink, (actor) => ask(actor, 'rafa@exemplo')),
  refused: board(
    {
      ...outside,
      startLogin: refuse('não há conta com este e-mail; para criar uma, abra o link de convite que te mandaram'),
    },
    ask,
  ),
  'dead-signup-link': board({
    ...withLink,
    signupLink: refuse('este convite não vale mais; peça um novo a quem te convidou'),
  }),
  server: board(outside, (actor) => actor.click('servidor: shade.exemplo.com')),
  expired: board({ ...outside, startLogin: waitingFor(1) }, async (actor) => {
    await ask(actor)
    await new Promise((resolve) => setTimeout(resolve, 2000))
  }),
  'expired-by-server': board(outside, async (actor) => {
    await ask(actor)
    await actor.click('Reenviar')
    actor.emit('login', { error: 'o pedido de entrada expirou; peça um novo' })
  }),
  'resend-failed': board(
    {
      ...outside,
      startLogin: (() => {
        let asked = 0
        return (form: LoginForm) =>
          asked++ === 0 ? waitingFor(598)(form) : refuse('não consegui falar com o servidor; confira a sua internet')()
      })(),
    },
    async (actor) => {
      await ask(actor)
      await actor.click('Reenviar')
    },
  ),
} satisfies Boards
