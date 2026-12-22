// @vitest-environment jsdom
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { actor } from '../../dev/actor'
import { sampleApi, signedIn } from '../../dev/samples'
import { api, type Transfer } from '../api'
import { App } from '../App'
import { shownToast } from '../components/toast'

vi.mock('@wailsio/runtime', () => import('../../dev/runtime'))

const g = globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
g.IS_REACT_ACT_ENVIRONMENT = true

const sending: Transfer = { id: 't1', role: 'sender', stage: 'offered', code: '4827', name: 'fotos', folder: true, files: 3, bytes: 30 }
const receiving: Transfer = { id: 't2', role: 'receiver', stage: 'claimed', peer: 'Lia', files: 1, bytes: 10 }
const sendFiles = vi.fn(async (..._: unknown[]) => sending)
const claimTransfer = vi.fn(async (..._: unknown[]) => receiving)
let root: Root

beforeEach(async () => {
  sendFiles.mockClear()
  claimTransfer.mockReset().mockResolvedValue(receiving)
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

const text = () => document.body.textContent
const transfers = (...list: Transfer[]) => act(async () => actor.emit('transfers', list))
const drop = () => act(async () => actor.emit('files_dropped', ['/home/rafa/fotos']))

it('sends and receives with the room interface off without asking', async () => {
  await drop()
  expect(sendFiles.mock.calls).toEqual([[['/home/rafa/fotos']]])

  await act(() => actor.click('Receber'))
  await act(() => actor.fill('Código de 4 dígitos', '4821'))
  await act(() => actor.click('Continuar'))
  expect(claimTransfer.mock.calls).toEqual([['4821']])
})

it('takes a drop only on the sending side, while it is free', async () => {
  await act(() => actor.click('Receber'))
  await drop()
  await act(() => actor.click('Enviar'))
  await transfers(sending)
  await drop()
  expect(sendFiles).not.toHaveBeenCalled()

  await transfers({ ...sending, stage: 'cancelled' })
  await drop()
  expect(sendFiles).toHaveBeenCalledTimes(1)
})

it('keeps each side while the person looks at the other or at another screen', async () => {
  await transfers(sending, receiving)
  expect(text()).toContain('Esperando digitarem o código')
  expect(text()).not.toContain('Lia quer te mandar')

  await act(() => actor.click('Receber'))
  await act(() => actor.click('Início'))
  await act(() => actor.click('Arquivos'))
  expect(text()).toContain('Lia quer te mandar')
  await act(() => actor.click('Enviar'))
  expect(text()).toContain('Esperando digitarem o código')
})

it('waits for the rooms network inside the code step, keeping the code typed', async () => {
  let refuse = (_: Error) => {}
  claimTransfer.mockReturnValue(new Promise((_, reject) => (refuse = reject)))
  await act(() => actor.click('Receber'))
  await act(() => actor.fill('Código de 4 dígitos', '4821'))
  await act(() => actor.click('Continuar'))
  await transfers({ id: 's', role: 'receiver', stage: 'starting', files: 0, bytes: 0 })
  expect(text()).toContain('Ligando a rede das salas…')
  expect(document.querySelector('input')!.value).toBe('4821')

  await transfers()
  await act(async () => refuse(new Error('código inválido ou expirado')))
  expect(text()).toContain('Código inválido ou expirado.')
  expect(document.querySelector('input')!.value).toBe('4821')
})

it('says that a transfer was cancelled, and frees its side', async () => {
  await transfers(sending)
  await transfers({ ...sending, stage: 'cancelled' })
  expect(shownToast()?.text).toBe('Transferência cancelada')
  expect(text()).toContain('Solte arquivos ou pastas aqui')
})
