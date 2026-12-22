// @vitest-environment jsdom
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { actor } from '../../dev/actor'
import { nameless, sampleApi, signedIn, signedOut } from '../../dev/samples'
import { api, type Link } from '../api'
import { App } from '../App'

vi.mock('@wailsio/runtime', () => import('../../dev/runtime'))

const g = globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
g.IS_REACT_ACT_ENVIRONMENT = true
// jsdom has no layout to scroll.
Element.prototype.scrollIntoView = () => {}

const link: Link = { kind: 'room', code: 'Q7L5NX', server: signedIn.server, server_host: signedIn.server_host }
const updateNickname = vi.fn<(nickname: string) => Promise<void>>()
let root: Root

beforeEach(() => {
  updateNickname.mockReset()
  updateNickname.mockImplementation(async (nickname) => named(nickname))
})
afterEach(() => {
  act(() => root.unmount())
  document.body.replaceChildren()
})

async function open(more: Partial<typeof api> = {}) {
  Object.assign(api, sampleApi, { state: async () => nameless, updateNickname, ...more })
  root = createRoot(document.body.appendChild(document.createElement('div')))
  await act(async () => root.render(<App />))
}
const named = (nickname: string) => actor.emit('state', { ...signedIn, account: { ...signedIn.account, nickname } })
const text = () => document.body.textContent
const asked = () => document.querySelector('h1')?.textContent === 'Como quer ser chamado?'
const dialog = () => document.querySelector('[role="dialog"]')
const title = () => dialog()?.querySelector('h2')?.textContent
const type = (typed: string) => act(() => actor.fill('Apelido', typed))
const click = (name: string) => act(() => actor.click(name))
const submit = () => act(async () => document.querySelector('form')!.requestSubmit())

it('asks an account without a nickname, showing its address, and then opens the app', async () => {
  await open()
  expect(asked()).toBe(true)
  expect(document.querySelector('input')!.value).toBe('')
  expect(document.activeElement).toBe(document.querySelector('input'))
  await submit()
  expect(text()).toContain('Escolha um apelido para as salas.')
  await type('Rafa Lima')
  expect(text()).toContain('Seu endereço nas salas vai ser rafa-lima.shade')
  await submit()
  expect(updateNickname).toHaveBeenCalledExactlyOnceWith('Rafa Lima')
  expect(asked()).toBe(false)
  expect(text()).toContain('Suas salas')
})

it('asks nothing of an account with a nickname', async () => {
  await open({ state: async () => signedIn })
  expect(asked()).toBe(false)
})

it('goes away when the nickname is chosen on another PC', async () => {
  await open()
  await act(async () => named('Rafa'))
  expect(asked()).toBe(false)
})

it('lets the person go on when the nickname can’t be saved, and asks the next account again', async () => {
  updateNickname.mockRejectedValue(new Error('não consegui falar com o servidor'))
  await open()
  await type('Rafa')
  await submit()
  expect(text()).toContain('Não consegui falar com o servidor.')
  expect(document.querySelector('input')!.value).toBe('Rafa')
  await click('Agora não')
  expect(asked()).toBe(false)
  expect(text()).toContain('Suas salas')

  await act(async () => actor.emit('state', signedOut))
  await act(async () => actor.emit('state', nameless))
  expect(asked()).toBe(true)
})

it('asks before creating a room, and goes on to it with the keyboard in place', async () => {
  await open({ rooms: async () => [] })
  await click('Agora não')
  await click('Criar sala')
  expect(title()).toBe('Como quer ser chamado?')
  await type('Rafa')
  await submit()
  expect(title()).toBe('Criar sala')
  expect(document.activeElement).toBe(dialog()!.querySelector('input'))
})

it('keeps a room link waiting for the nickname', async () => {
  await open({ takeLink: async () => link })
  await click('Agora não')
  expect(title()).toBe('Como quer ser chamado?')
  await type('Rafa')
  await submit()
  expect(title()).toBe('Entrar com código')
  expect(dialog()!.querySelector('input')!.value).toBe('Q7L-5NX')
})

it('calls the account by its email where its nickname would be', async () => {
  await open({ reopenedScreen: async () => JSON.stringify({ name: 'settings' }) })
  await click('Agora não')
  expect(document.querySelector('[aria-haspopup="menu"]')!.getAttribute('aria-label')).toContain(signedIn.account.email)
  expect(text()!.split(signedIn.account.email)).toHaveLength(2)
})

it('waits for the server before asking, as the nickname may be from another PC', async () => {
  await open({ state: async () => ({ ...nameless, account_checked: false }) })
  expect(asked()).toBe(false)
  expect(document.querySelector('button')).toBeNull()
  await act(async () => actor.emit('state', nameless))
  expect(asked()).toBe(true)
})
