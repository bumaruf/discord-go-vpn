// @vitest-environment jsdom
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { actor } from '../../dev/actor'
import { sampleApi, signedIn } from '../../dev/samples'
import { api, type Transfer } from '../api'
import { App } from '../App'

vi.mock('@wailsio/runtime', () => import('../../dev/runtime'))

const g = globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
g.IS_REACT_ACT_ENVIRONMENT = true

const transfer: Transfer = { id: 't1', role: 'receiver', stage: 'claimed', peer: 'Lia', files: 1, bytes: 10 }
const sendFiles = vi.fn(async (..._: unknown[]) => transfer)
const claimTransfer = vi.fn(async (..._: unknown[]) => transfer)
let root: Root

beforeEach(async () => {
  sendFiles.mockClear()
  claimTransfer.mockClear()
  Object.assign(api, sampleApi, {
    state: async () => ({ ...signedIn, network: { state: 'off' } }),
    reopenedScreen: async () => JSON.stringify({ name: 'transfers' }),
    sendFiles,
    claimTransfer,
  })
  root = createRoot(document.body.appendChild(document.createElement('div')))
  await act(async () => root.render(<App />))
})
afterEach(() => {
  act(() => root.unmount())
  document.body.replaceChildren()
})

it('sends and receives with the room interface off without asking', async () => {
  await act(async () => actor.emit('files_dropped', ['/home/rafa/fotos']))
  expect(sendFiles.mock.calls).toEqual([[['/home/rafa/fotos']]])

  await act(() => actor.fill('Código de transferência', '4821'))
  await act(() => actor.click('Continuar'))
  expect(claimTransfer.mock.calls).toEqual([['4821']])
})

it('says on the card that the connection is only for the transfer', async () => {
  await act(async () => actor.emit('transfers', [{ ...transfer, stage: 'moving' }]))
  expect(document.body.textContent).toContain('A conexão com Lia abre só para esta transferência')
})
