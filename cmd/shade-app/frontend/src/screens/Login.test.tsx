// @vitest-environment jsdom
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { signedOut } from '../../dev/samples'
import { api, type Link } from '../api'
import { Login } from './Login'

vi.mock('../api', async (original) => ({
  ...(await original<typeof import('../api')>()),
  api: { startLogin: vi.fn(), cancelLogin: vi.fn(), signupLink: vi.fn() },
  on: () => () => {},
}))

const g = globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
g.IS_REACT_ACT_ENVIRONMENT = true

const state = { ...signedOut, server: '' }
const signup: Link = { kind: 'signup', code: 'K7Q4MXR2', server: 'https://casa.exemplo.com' }

let root: Root

beforeEach(() => {
  vi.mocked(api.signupLink).mockResolvedValue({ label: 'Turma do Valheim' })
  vi.mocked(api.startLogin).mockImplementation(async ({ email }) => ({
    email,
    code: '4821',
    expires_at: new Date(Date.now() + 600_000).toISOString(),
  }))
  root = createRoot(document.body.appendChild(document.createElement('div')))
})
afterEach(() => {
  act(() => root.unmount())
  document.body.replaceChildren()
  vi.clearAllMocks()
})

const show = (links: { invite?: Link; roomServer?: string } = {}) =>
  act(async () =>
    root.render(
      <Login state={state} invite={links.invite ?? null} roomServer={links.roomServer ?? ''} onDropInvite={() => {}} />,
    ),
  )
const page = () => document.body.textContent
const click = (name: string) =>
  act(async () => [...document.querySelectorAll('button')].find((b) => b.textContent === name)!.click())
const type = (field: string, text: string) =>
  act(async () => {
    const input = document.querySelector<HTMLInputElement>(`input[name=${field}]`)!
    // React ignores a value set on the node itself.
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(input, text)
    input.dispatchEvent(new Event('input', { bubbles: true }))
  })

it('says what is missing in the email without asking the server', async () => {
  await show()
  await type('email', 'rafa@exemplo')
  await click('Enviar link de entrada')
  expect(page()).toContain('falta o domínio')
  expect(api.startLogin).not.toHaveBeenCalled()
})

it('signs up on the server of the signup link', async () => {
  await show({ invite: signup })
  expect(page()).toContain('servidor: casa.exemplo.com')
  await type('email', 'rafa@exemplo.com')
  await type('nickname', 'Rafa')
  await click('Enviar link de entrada')
  expect(api.startLogin).toHaveBeenCalledWith({
    server: signup.server,
    email: 'rafa@exemplo.com',
    invite_code: signup.code,
    nickname: 'Rafa',
  })
})

it('asks again what it asked, whatever link opened meanwhile', async () => {
  await show()
  await type('email', 'rafa@exemplo.com')
  await click('Enviar link de entrada')
  await show({ roomServer: 'https://outro.exemplo.com' })
  await click('Reenviar')
  const [first, again] = vi.mocked(api.startLogin).mock.calls
  expect(again).toEqual(first)

  await click('Trocar e-mail')
  expect(page()).toContain('servidor: outro.exemplo.com')
})

it('starts over with a signup link opened while waiting', async () => {
  await show()
  await type('email', 'rafa@exemplo.com')
  await click('Enviar link de entrada')
  await show({ invite: signup })
  expect(api.cancelLogin).toHaveBeenCalled()
  expect(page()).toContain('Criar sua conta')
})

it('shows why a resend failed, still waiting on the first email', async () => {
  await show()
  await type('email', 'rafa@exemplo.com')
  await click('Enviar link de entrada')
  vi.mocked(api.startLogin).mockRejectedValueOnce(new Error('o servidor não respondeu'))
  await click('Reenviar')
  expect(page()).toContain('O servidor não respondeu.')
  expect(page()).toContain('Esperando a confirmação')
})
