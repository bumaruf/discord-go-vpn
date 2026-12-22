// @vitest-environment jsdom
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { nameless, sampleApi, signedIn, signedOut } from '../../dev/samples'
import { api, type State } from '../api'
import { App } from '../App'

vi.mock('@wailsio/runtime', () => import('../../dev/runtime'))

const g = globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
g.IS_REACT_ACT_ENVIRONMENT = true
// jsdom has no layout to scroll.
Element.prototype.scrollIntoView = () => {}

let root: Root
beforeEach(() => {
  root = createRoot(document.body.appendChild(document.createElement('div')))
})
afterEach(() => {
  act(() => root.unmount())
  document.body.replaceChildren()
})

const windowApi = {
  minimiseWindow: vi.fn(async () => {}),
  closeWindow: vi.fn(async () => {}),
}

async function open(frameless: boolean, more: object = {}) {
  Object.values(windowApi).forEach((call) => call.mockClear())
  Object.assign(api, sampleApi, windowApi, { frameless: async () => frameless }, more)
  await act(async () => root.render(<App />))
}

const buttons = () => [...document.querySelectorAll<HTMLElement>('[role="group"][aria-label="Janela"] button')]
const labels = () => buttons().map((b) => b.getAttribute('aria-label'))
const dragArea = () => document.querySelector<HTMLElement>('[data-window-drag]')
const mouse = (el: Element, type: string) => {
  const e = new MouseEvent(type, { bubbles: true, cancelable: true })
  act(() => void el.dispatchEvent(e))
  return e
}

it.each<[string, () => Promise<State>]>([
  ['the app', async () => signedIn],
  ['sign-in', async () => signedOut],
  ['the first nickname', async () => nameless],
  ['signing out', async () => ({ ...signedIn, signing_out: true })],
  ['loading', () => new Promise(() => {})],
])('has the window buttons and an area to drag it on %s', async (_, state) => {
  await open(true, { state })
  expect(labels()).toEqual(['Minimizar', 'Fechar'])
  expect(dragArea()).not.toBeNull()
})

it('leaves them to the system where it draws the title bar', async () => {
  await open(false)
  expect(buttons()).toEqual([])
  expect(dragArea()).toBeNull()
})

it('asks the Go side, each button for its own', async () => {
  await open(true)
  const calls = [windowApi.minimiseWindow, windowApi.closeWindow]
  buttons().forEach((button, i) => {
    act(() => button.click())
    expect(calls.map((c) => c.mock.calls.length)).toEqual(calls.map((_, j) => (j <= i ? 1 : 0)))
  })
})

it('stays out of the Tab order and leaves the focus where it was', async () => {
  await open(true)
  for (const button of buttons()) {
    expect(button.tabIndex).toBe(-1)
    expect(mouse(button, 'mousedown').defaultPrevented).toBe(true)
  }
})

it('drags by no control', async () => {
  await open(true)
  expect(dragArea()!.childElementCount).toBe(0)
  expect(document.querySelectorAll('[data-window-drag]')).toHaveLength(1)
})

it('keeps a dialog open while the window is moved', async () => {
  await open(true, { reopenedScreen: async () => JSON.stringify({ name: 'new', mode: 'create' }) })
  expect(document.querySelector('[role="dialog"]')).not.toBeNull()
  mouse(dragArea()!, 'mousedown')
  expect(document.querySelector('[role="dialog"]')).not.toBeNull()
})
