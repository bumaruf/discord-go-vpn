// @vitest-environment jsdom
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { actor } from '../../dev/actor'
import { hover } from '../../dev/hover'
import { sampleApi, signedIn, signedOut } from '../../dev/samples'
import { api, type LoginForm, type State } from '../api'
import { App } from '../App'
import { resendWaitMs } from '../login'

vi.mock('@wailsio/runtime', () => import('../../dev/runtime'))

const g = globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
g.IS_REACT_ACT_ENVIRONMENT = true
// jsdom has no layout to scroll.
Element.prototype.scrollIntoView = () => {}

const email = 'rafa@exemplo.com'
const key = 'SHADE-RE5T-SMNJ-H8QB'
const sent = (form: LoginForm) => ({
  email: form.email,
  expires_at: new Date(Date.now() + 600_000).toISOString(),
  key_required: false,
})
const unknown = (form: LoginForm) => (form.access_key ? sent(form) : { email: form.email, expires_at: '', key_required: true })

let root: Root
const startLogin = vi.fn<typeof api.startLogin>()
const enterCode = vi.fn<typeof api.enterCode>()
const cancelLogin = vi.fn(async () => {})

beforeEach(() => {
  startLogin.mockImplementation(async (form) => sent(form))
  enterCode.mockResolvedValue({ error: '', over: false })
})
afterEach(() => {
  act(() => root.unmount())
  document.body.replaceChildren()
  vi.useRealTimers()
  vi.resetAllMocks()
})

async function open(more: Partial<typeof api> = {}, state: State = signedOut) {
  Object.assign(api, sampleApi, { state: async () => state, startLogin, enterCode, cancelLogin, ...more })
  root = createRoot(document.body.appendChild(document.createElement('div')))
  await act(async () => root.render(<App />))
}
const page = () => document.body.textContent
const title = () => document.querySelector('h1')!.textContent
const field = (name: string) => document.querySelector<HTMLInputElement>(`input[name=${name}]`)
const fill = (label: string, text: string) => act(() => actor.fill(label, text))
const click = (name: string) => act(() => actor.click(name))
const press = (...keys: string[]) => act(() => actor.press(...keys))
const ask = async () => {
  await fill('E-mail', email)
  await click('Continuar')
}

it('says what is wrong with the email before asking the server', async () => {
  await open()
  await fill('E-mail', 'rafa@exemplo')
  await click('Continuar')
  expect(page()).toContain('falta o domínio')
  expect(startLogin).not.toHaveBeenCalled()
})

it('signs in with the email and the code, which goes by itself on the last digit', async () => {
  await open()
  await ask()
  expect(startLogin).toHaveBeenCalledWith({ server: signedOut.server, email, access_key: '' })
  expect(title()).toBe('Digite o código')
  await press(...'48291')
  expect(enterCode).not.toHaveBeenCalled()
  await press('3')
  expect(enterCode).toHaveBeenCalledWith('482913')
  expect(page()).toContain('Conferindo…')
})

it('asks a new email for the key on the same screen, keeping the email', async () => {
  startLogin.mockImplementation(async (form) => unknown(form))
  await open()
  expect(field('key')).toBeNull()
  await ask()
  expect(title()).toBe('Criar sua conta')
  expect(field('email')!.value).toBe(email)
  expect(document.activeElement).toBe(field('key'))
  expect(document.querySelector('[role=alert]')?.textContent ?? '').toBe('')

  await click('Continuar')
  expect(page()).toContain('Cole a chave de acesso que te mandaram.')
  expect(startLogin).toHaveBeenCalledTimes(1)

  await act(async () => {
    const e = new Event('paste', { bubbles: true, cancelable: true })
    field('key')!.dispatchEvent(Object.assign(e, { clipboardData: { getData: () => `3. Cole esta chave:\n\n${key}` } }))
  })
  expect(field('key')!.value).toBe(key)
  await click('Continuar')
  expect(startLogin).toHaveBeenLastCalledWith({ server: signedOut.server, email, access_key: key })
  expect(title()).toBe('Digite o código')
})

it('forgets the key once the email is corrected', async () => {
  startLogin.mockImplementation(async (form) => (form.email === email ? sent(form) : unknown(form)))
  await open()
  await fill('E-mail', 'rafaa@exemplo.com')
  await click('Continuar')
  expect(field('key')).not.toBeNull()
  await fill('E-mail', email)
  expect(field('key')).toBeNull()
  await click('Continuar')
  expect(title()).toBe('Digite o código')
})

it('tries the access left by v1 again when asked again without a key', async () => {
  startLogin.mockImplementationOnce(async (form) => ({ ...unknown(form), key_problem: 'o servidor não respondeu' }))
  await open({}, { ...signedOut, saved_connection_token: true })
  await ask()
  expect(field('key')).not.toBeNull()
  await click('Continuar')
  expect(startLogin).toHaveBeenLastCalledWith({ server: signedOut.server, email, access_key: '' })
  expect(title()).toBe('Digite o código')
})

it('says why a key was refused, keeping it', async () => {
  startLogin.mockImplementation(async (form) => {
    if (form.access_key) throw new Error('esta chave de acesso não vale')
    return unknown(form)
  })
  await open()
  await ask()
  await fill('Chave de acesso', key)
  await click('Continuar')
  expect(page()).toContain('Esta chave de acesso não vale.')
  expect(field('key')!.value).toBe(key)
})

it('says why the access left by v1 didn’t stand for the key', async () => {
  startLogin.mockImplementation(async (form) => ({ ...unknown(form), key_problem: 'o convite da versão antiga foi revogado' }))
  await open({}, { ...signedOut, saved_connection_token: true })
  expect(page()).toContain('o seu acesso antigo vale como chave')
  await ask()
  expect(page()).toContain('O convite da versão antiga foi revogado.')
})

it('takes another code after a wrong one, until the login is over', async () => {
  enterCode.mockResolvedValueOnce({ error: 'código errado', over: false })
  await open()
  await ask()
  await press(...'111111')
  const input = document.querySelector('input')!
  expect(page()).toContain('Código errado.')
  expect(input.value).toBe('')
  expect(input.readOnly).toBe(false)

  enterCode.mockResolvedValueOnce({ error: 'código errado muitas vezes; peça outro', over: true })
  await press(...'111111')
  expect(page()).toContain('peça outro')
  expect(input.readOnly).toBe(true)
})

it('takes a pasted code, alone or inside the email’s subject', async () => {
  await open()
  await ask()
  await fill('Código de 6 dígitos', 'nada aqui')
  expect(page()).toContain('Não achei um código')
  await fill('Código de 6 dígitos', 'Código 482913: confirmar entrada')
  expect(enterCode).toHaveBeenCalledWith('482913')
})

it('sends another code only after a while, asking what it asked', async () => {
  vi.useFakeTimers({ toFake: ['Date', 'setInterval', 'clearInterval'] })
  await open()
  await ask()
  expect(page()).toContain('Reenviar em 0:30')
  await act(async () => vi.advanceTimersByTime(resendWaitMs + 1000))
  await press(...'48')
  await click('Reenviar código')
  const [first, again] = startLogin.mock.calls
  expect(again).toEqual(first)
  expect(document.querySelector('input')!.value).toBe('')
  expect(page()).toContain('Reenviar em 0:')
})

it('shows why another code couldn’t be sent, still taking the first', async () => {
  vi.useFakeTimers({ toFake: ['Date', 'setInterval', 'clearInterval'] })
  await open()
  await ask()
  await act(async () => vi.advanceTimersByTime(resendWaitMs + 1000))
  startLogin.mockRejectedValueOnce(new Error('o servidor não respondeu'))
  await click('Reenviar código')
  expect(page()).toContain('O servidor não respondeu.')
  expect(document.querySelector('input')!.readOnly).toBe(false)

  enterCode.mockResolvedValueOnce({ error: 'código errado', over: false })
  await press(...'111111')
  expect(page()).toContain('Código errado.')
})

it('stays on the email when the person goes back while another code is asked for', async () => {
  vi.useFakeTimers({ toFake: ['Date', 'setInterval', 'clearInterval'] })
  await open()
  await ask()
  await act(async () => vi.advanceTimersByTime(resendWaitMs + 1000))
  let answer = () => {}
  startLogin.mockImplementationOnce((form) => new Promise((resolve) => (answer = () => resolve(sent(form)))))
  await click('Reenviar código')
  await click('Trocar e-mail')
  await act(async () => answer())
  expect(title()).toBe('Entrar no Shade')
})

it('goes back to the email it had', async () => {
  await open()
  await ask()
  await click('Trocar e-mail')
  expect(cancelLogin).toHaveBeenCalled()
  expect(field('email')!.value).toBe(email)
})

it('asks about a link’s server only once, even if the server is edited after', async () => {
  const link = { code: 'K7Q4MX', server: 'https://casa.exemplo.com', server_host: 'casa.exemplo.com' }
  await open({ takeLink: async () => link })
  await click('Confio, continuar')
  await click('Trocar o servidor: casa.exemplo.com')
  await fill('Servidor', 'https://casa.exemplo.co')
  expect(title()).toBe('Entrar no Shade')
})

it('sends nothing to the server of a link the person doesn’t trust', async () => {
  const link = { code: 'K7Q4MX', server: 'https://casa.exemplo.com', server_host: 'casa.exemplo.com' }
  await open({ takeLink: async () => link })
  await click('Não usar esse servidor')
  expect(page()).toContain('servidor: shade.exemplo.com')
  await ask()
  expect(startLogin).toHaveBeenLastCalledWith({ server: signedOut.server, email, access_key: '' })
})

it('keeps a room link through signing up, on the room’s server', async () => {
  const link = { code: 'K7Q4MX', server: 'https://casa.exemplo.com', server_host: 'casa.exemplo.com' }
  let state = signedOut
  startLogin.mockImplementation(async (form) => unknown(form))
  await open({ state: async () => state, takeLink: async () => link })
  expect(title()).toBe('Link de outro servidor')
  expect(page()).toContain('K7Q-4MX')
  expect(field('email')).toBeNull()
  await click('Confio, continuar')
  expect(page()).toContain('servidor: casa.exemplo.com')
  await ask()
  await fill('Chave de acesso', key)
  await click('Continuar')
  expect(startLogin).toHaveBeenLastCalledWith({ server: link.server, email, access_key: key })
  await press(...'482913')

  state = { ...signedIn, server: link.server, server_host: link.server_host }
  await act(async () => actor.emit('state', state))
  expect(document.querySelector('[role=dialog] h2')!.textContent).toBe('Entrar com código')
  expect(document.querySelector<HTMLInputElement>('[role=dialog] input')!.value).toBe('K7Q4MX')
})

it('leaves no tooltip over the field that takes the place of the server', async () => {
  await open()
  const server = [...document.querySelectorAll('button')].find((b) => b.textContent === 'servidor: shade.exemplo.com')!
  expect(document.querySelector('[title]')).toBeNull()
  expect(server.getAttribute('aria-label')).toBe('Trocar o servidor: shade.exemplo.com')
  await act(async () => hover(server))
  expect(document.querySelector('[role="tooltip"]')!.textContent).toBe('Trocar o servidor: shade.exemplo.com')
  await click('Trocar o servidor: shade.exemplo.com')
  expect(document.activeElement).toBe(document.querySelector('input[placeholder="shade.exemplo.com"]'))
  expect(document.querySelector('[role="tooltip"]')).toBeNull()
})
