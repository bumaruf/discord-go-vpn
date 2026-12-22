// @vitest-environment jsdom
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { actor } from '../../dev/actor'
import { sampleApi, signedIn, signedOut } from '../../dev/samples'
import { api } from '../api'
import { App } from '../App'

vi.mock('@wailsio/runtime', () => import('../../dev/runtime'))

const g = globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
g.IS_REACT_ACT_ENVIRONMENT = true

/** Whether the system starts the app, and why it refuses to change it. */
let starts: boolean
let refusal: string
const logout = vi.fn(async () => {})
let root: Root

beforeEach(() => {
  starts = true
  refusal = ''
  logout.mockClear()
})
afterEach(() => {
  act(() => root.unmount())
  document.body.replaceChildren()
})

async function open() {
  Object.assign(api, sampleApi, {
    reopenedScreen: async () => JSON.stringify({ name: 'settings' }),
    autostart: async () => starts,
    setAutostart: async (on: boolean) => {
      if (refusal) throw new Error(refusal)
      starts = on
    },
    logout,
  })
  root = createRoot(document.body.appendChild(document.createElement('div')))
  await act(async () => root.render(<App />))
}
const click = (name: string) => act(() => actor.click(name))
const switches = () => [...document.querySelectorAll('main [role="switch"]')]
const isOn = () => switches()[0].getAttribute('aria-checked') === 'true'
const alert = () => document.querySelector('main [role="alert"]')?.textContent

it('turns the start with the system off and on', async () => {
  await open()
  expect(switches()).toHaveLength(1)
  expect(isOn()).toBe(true)
  await click('Iniciar com o sistema')
  expect([starts, isOn()]).toEqual([false, false])
  await click('Iniciar com o sistema')
  expect([starts, isOn()]).toEqual([true, true])
})

it.each([true, false])('keeps showing what the system does when it refuses the change (starting: %s)', async (before) => {
  starts = before
  refusal = 'permissão negada'
  await open()
  await click('Iniciar com o sistema')
  expect(isOn()).toBe(before)
  expect(alert()).toBe('Não deu para mudar: permissão negada')

  refusal = ''
  await click('Iniciar com o sistema')
  expect(isOn()).toBe(!before)
  expect(alert()).toBeUndefined()
})

it('follows a change made in the settings of the system', async () => {
  await open()
  starts = false
  await act(async () => window.dispatchEvent(new Event('focus')))
  expect(isOn()).toBe(false)
})

it('leaves nothing to click while signing out, until the sign-in screen takes over', async () => {
  await open()
  await click('Sair da conta')
  expect(logout).toHaveBeenCalledOnce()
  await act(async () => actor.emit('state', { ...signedIn, signing_out: true }))
  expect(document.body.textContent).toContain('Saindo da conta…')
  expect(document.querySelector('button')).toBeNull()
  await act(async () => actor.emit('state', signedOut))
  expect(document.querySelector('main [role="switch"]')).toBeNull()
})
