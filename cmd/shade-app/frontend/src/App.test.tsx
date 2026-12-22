// @vitest-environment jsdom
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, expect, it, vi } from 'vitest'
import { actor } from '../dev/actor'
import { rooms, sampleApi } from '../dev/samples'
import { api } from './api'
import { App } from './App'
import { shownToast } from './components/toast'

vi.mock('@wailsio/runtime', () => import('../dev/runtime'))

const g = globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
g.IS_REACT_ACT_ENVIRONMENT = true
// jsdom has no layout to scroll.
Element.prototype.scrollIntoView = () => {}

let root: Root

async function reopen(screen: object) {
  Object.assign(api, sampleApi, { reopenedScreen: async () => JSON.stringify(screen) })
  root = createRoot(document.body.appendChild(document.createElement('div')))
  await act(async () => root.render(<App />))
}
afterEach(() => {
  act(() => root.unmount())
  document.body.replaceChildren()
})

const bar = () => document.querySelector('header')!
const lit = () => bar().querySelector('[aria-current="page"]')?.firstChild?.textContent

it.each([
  [{ name: 'home' }, 'Início'],
  [{ name: 'rooms' }, 'Salas'],
  [{ name: 'room', id: rooms[0].id }, 'Salas'],
  [{ name: 'new', mode: 'join' }, 'Salas'],
  [{ name: 'transfers' }, 'Arquivos'],
  [{ name: 'settings' }, undefined],
])('reopens on %o with its tab lit and no tunnel in the bar', async (screen, tab) => {
  await reopen(screen)
  expect(lit()).toBe(tab)
  expect(bar().textContent).not.toMatch(/túnel/i)
})

it('keeps the room on screen for a window that reopens', async () => {
  await reopen({ name: 'room', id: rooms[1].id })
  const setScreen = vi.fn(async (_: string) => {})
  api.setScreen = setScreen
  for (const tab of ['Arquivos', 'Salas'])
    await act(async () => [...bar().querySelectorAll('button')].find((b) => b.textContent!.startsWith(tab))!.click())
  expect(document.querySelector('h1')!.textContent).toBe(rooms[1].name)
  expect(JSON.parse(setScreen.mock.lastCall![0])).toEqual({ name: 'room', id: rooms[1].id })
})

it('keeps Tab going round the window', async () => {
  await reopen({ name: 'home' })
  /** Whether the app moved the focus itself, and not the browser. */
  const tab = (shiftKey = false) => {
    // As WebKitGTK sends Shift+Tab.
    const e = new KeyboardEvent('keydown', { key: shiftKey ? 'Unidentified' : 'Tab', code: 'Tab', shiftKey, bubbles: true, cancelable: true })
    act(() => void document.activeElement!.dispatchEvent(e))
    return e.defaultPrevented
  }
  const all = [...document.querySelectorAll('button')]
  all.at(-1)!.focus()
  expect(tab()).toBe(true)
  expect(document.activeElement).toBe(all[0])
  expect(tab()).toBe(false)
  expect(tab(true)).toBe(true)
  expect(document.activeElement).toBe(all.at(-1))
  expect(tab(true)).toBe(false)
  all.at(-1)!.blur()
  expect(tab()).toBe(true)
  expect(document.activeElement).toBe(all[0])
})

it('confirms a created room and its copied invitation, and opens it', async () => {
  await reopen({ name: 'new', mode: 'create' })
  api.createRoom = async () => rooms[1]
  await act(() => actor.fill('Nome da sala', rooms[1].name))
  await act(() => actor.click('Criar e copiar convite'))
  expect(shownToast()?.text).toBe('Sala criada, convite copiado')
  expect(document.querySelector('h1')!.textContent).toBe(rooms[1].name)
})
