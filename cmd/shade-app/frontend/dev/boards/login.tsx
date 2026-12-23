import { App } from '../../src/App'
import type { LoginForm } from '../../src/api'
import type { Actor } from '../actor'
import type { Api, Board, Boards } from '../board'
import { me, signedOut } from '../samples'

const sentFor = (seconds: number) => async (form: LoginForm) => ({
  email: form.email,
  expires_at: new Date(Date.now() + seconds * 1000).toISOString(),
  key_required: false,
})
const newEmail = (key_problem?: string) => async (form: LoginForm) =>
  form.access_key ? sentFor(598)(form) : { email: form.email, expires_at: '', key_required: true, key_problem }

const outside: Partial<Api> = {
  state: async () => signedOut,
  startLogin: sentFor(598),
  enterCode: async () => ({ error: 'código errado; confira o e-mail mais novo', over: false }),
  cancelLogin: async () => {},
}
const refuse = (reason: string) => async () => Promise.reject(new Error(reason))
const board = (api: Partial<Api> = {}, play?: Board['play']): Board => ({ render: () => <App />, api: { ...outside, ...api }, play })

const ask = async (actor: Actor, email = me.email) => {
  await actor.fill('E-mail', email)
  await actor.click('Continuar')
}
const giveKey = async (actor: Actor, key = 'SHADE-RE5T-SMNJ-H8QB') => {
  await ask(actor)
  await actor.fill('Chave de acesso', key)
  await new Promise((painted) => requestAnimationFrame(painted))
  await actor.click('Continuar')
}
const type = async (actor: Actor, code: string) => {
  await ask(actor)
  await actor.press(...code)
}
const v1 = { state: async () => ({ ...signedOut, saved_connection_token: true }) }

export default {
  email: board(),
  'bad-email': board({}, (actor) => ask(actor, 'rafa.exemplo.com')),
  sending: board({ startLogin: () => new Promise(() => {}) }, ask),
  offline: board({ startLogin: refuse('não consegui falar com o servidor; confira a sua internet') }, ask),
  v1: board(v1),
  room: board({ takeLink: async () => ({ code: 'K7Q4MX', server: signedOut.default_server, server_host: 'shade.exemplo.com' }) }),
  'room-elsewhere': board({ takeLink: async () => ({ code: 'K7Q4MX', server: 'https://casa.exemplo.com', server_host: 'casa.exemplo.com' }) }),
  server: board({}, (actor) => actor.click('Trocar o servidor: shade.exemplo.com')),
  'tip-server': board({}, (actor) => actor.hover('Trocar o servidor: shade.exemplo.com')),
  key: board({ startLogin: newEmail() }, ask),
  'key-empty': board({ startLogin: newEmail() }, (actor) => giveKey(actor, '')),
  'key-refused': board(
    {
      startLogin: async (form) =>
        form.access_key ? refuse('esta chave de acesso não vale: confira, ou peça outra a quem te convidou')() : newEmail()(form),
    },
    giveKey,
  ),
  'key-after-v1': board(
    { ...v1, startLogin: newEmail('o convite da versão antiga foi revogado; peça uma chave de acesso a quem te convidou') },
    ask,
  ),
  code: board({}, ask),
  'code-half': board({}, (actor) => type(actor, '482')),
  'code-checking': board({ enterCode: () => new Promise(() => {}) }, (actor) => type(actor, '482913')),
  'code-wrong': board({}, (actor) => type(actor, '482914')),
  'code-over': board({ enterCode: async () => ({ error: 'código errado muitas vezes; peça outro', over: true }) }, (actor) =>
    type(actor, '482914'),
  ),
  'code-expired': board({ startLogin: sentFor(1) }, async (actor) => {
    await ask(actor)
    await new Promise((resolve) => setTimeout(resolve, 2000))
  }),
  'code-long-email': board({}, (actor) => ask(actor, 'maria.eduarda.dos.santos.albuquerque@universidade-federal.exemplo.com.br')),
} satisfies Boards
