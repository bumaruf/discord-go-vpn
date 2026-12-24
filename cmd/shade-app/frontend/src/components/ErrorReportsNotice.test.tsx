// @vitest-environment jsdom
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, expect, it, vi } from 'vitest'
import { actor } from '../../dev/actor'
import { sampleApi, signedIn, signedOut } from '../../dev/samples'
import { api, type State } from '../api'
import { App } from '../App'

vi.mock('@wailsio/runtime', () => import('../../dev/runtime'))

const g = globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
g.IS_REACT_ACT_ENVIRONMENT = true

// jsdom has no layout to scroll.
Element.prototype.scrollIntoView = () => {}

let root: Root
let asked: boolean[]

async function open(state: State) {
  asked = []
  Object.assign(api, sampleApi, {
    state: async () => state,
    setErrorReports: async (on: boolean) => {
      asked.push(on)
      actor.emit('state', { ...state, error_reports: on ? 'on' : 'off' })
    },
  })
  root = createRoot(document.body.appendChild(document.createElement('div')))
  await act(async () => root.render(<App />))
}
afterEach(() => {
  act(() => root.unmount())
  document.body.replaceChildren()
})
const notice = () => document.querySelector('[role="dialog"], dialog')

it.each([
  ['Entendi', true],
  ['Fechar', true],
  ['Desligar', false],
])('goes away for good with "%s"', async (button, on) => {
  await open({ ...signedIn, error_reports: 'not_told' })
  expect(notice()?.textContent).toContain('Seu IP, e-mail, salas, arquivos e conversas não vão.')
  await act(() => actor.click(button))
  expect(asked).toEqual([on])
  expect(notice()).toBeNull()
})

it('comes before signing in too', async () => {
  await open({ ...signedOut, error_reports: 'not_told' })
  expect(notice()).not.toBeNull()
})

it.each(['on', 'off', ''] as const)('is not shown with the choice "%s"', async (choice) => {
  await open({ ...signedIn, error_reports: choice })
  expect(notice()).toBeNull()
})

it('stays when the answer could not be saved', async () => {
  await open({ ...signedIn, error_reports: 'not_told' })
  api.setErrorReports = async () => {
    throw new Error('disco cheio')
  }
  await act(() => actor.click('Desligar'))
  expect(notice()?.textContent).toMatch(/disco cheio/i)
})
