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
Element.prototype.scrollIntoView = () => {}

const sending: Transfer = { id: 't1', role: 'sender', stage: 'offered', code: '4827', name: 'fotos', folder: true, files: 3, bytes: 30 }
const receiving: Transfer = { id: 't2', role: 'receiver', stage: 'claimed', peer: 'Lia', files: 1, bytes: 10 }
const sendFiles = vi.fn(async (..._: unknown[]) => sending)
const claimTransfer = vi.fn(async (..._: unknown[]) => receiving)
let root: Root

beforeEach(async () => {
  sendFiles.mockClear()
  for (const request of Object.values(requests)) request.mockReset().mockResolvedValue(undefined)
  pickFiles.mockReset().mockResolvedValue([])
  resendFiles.mockReset().mockResolvedValue(sending)
  claimTransfer.mockReset().mockResolvedValue(receiving)
  Object.assign(api, sampleApi, {
    state: async () => ({ ...signedIn, network: { state: 'off' } }),
    reopenedScreen: async () => JSON.stringify({ name: 'transfers' }),
    sendFiles,
    claimTransfer,
    pickFiles,
    resendFiles,
    ...requests,
  })
  root = createRoot(document.body.appendChild(document.createElement('div')))
  await act(async () => root.render(<App />))
})
afterEach(() => {
  vi.useRealTimers()
  act(() => root.unmount())
  document.body.replaceChildren()
})

const pickFiles = vi.fn(async (): Promise<string[]> => [])
const resendFiles = vi.fn(async (..._: unknown[]) => sending)
const requests = { cancelTransfer: vi.fn(), acceptTransfer: vi.fn(), declineTransfer: vi.fn(), dismissTransfer: vi.fn() }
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

it('keeps the keyboard on the button that failed, to try again', async () => {
  const { acceptTransfer } = requests
  await act(() => actor.click('Receber'))
  await transfers(receiving)
  let fail = (_: Error) => {}
  acceptTransfer.mockImplementation(() => new Promise((_, reject) => (fail = reject)))
  const accept = [...document.querySelectorAll<HTMLButtonElement>('section button')].find((b) => b.textContent === 'Receber')!
  await act(async () => accept.click())
  // A browser takes the focus from a disabled button.
  expect([accept.disabled, accept.getAttribute('aria-disabled')]).toEqual([false, 'true'])
  expect(text()).toContain('Ligando a rede das salas…')
  await act(async () => accept.click())
  expect(acceptTransfer).toHaveBeenCalledOnce()
  await act(async () => fail(new Error('o serviço do Shade não está respondendo')))
  expect(text()).toContain('O serviço do Shade não está respondendo.')
  await act(async () => accept.click())
  expect(acceptTransfer).toHaveBeenCalledTimes(2)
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

it('sends the files picked in the dialog, and nothing when it is cancelled', async () => {
  await act(() => actor.click('Escolher arquivos'))
  expect(sendFiles).not.toHaveBeenCalled()

  let picked = (_: string[]) => {}
  pickFiles.mockReturnValue(new Promise((resolve) => (picked = resolve)))
  await act(() => actor.click('Escolher arquivos'))
  await act(() => actor.click('Escolher arquivos'))
  await drop()
  expect(pickFiles).toHaveBeenCalledTimes(2)
  expect(sendFiles).not.toHaveBeenCalled()
  await act(async () => picked(['/home/rafa/a.txt', '/home/rafa/b.txt']))
  expect(sendFiles.mock.calls).toEqual([[['/home/rafa/a.txt', '/home/rafa/b.txt']]])
})

it('says why the dialog did not open', async () => {
  pickFiles.mockRejectedValue(new Error('o seletor não abriu'))
  await act(() => actor.click('Escolher arquivos'))
  expect(text()).toContain('O seletor não abriu.')
})

it('sends a stopped send again, or says which file is gone', async () => {
  await transfers({ ...sending, stage: 'failed', error: 'a conexão caiu' })
  resendFiles.mockRejectedValueOnce(new Error('não encontrei fotos/a.jpg neste PC'))
  await act(() => actor.click('Gerar outro código'))
  expect(resendFiles).toHaveBeenCalledWith('t1')
  expect(text()).toContain('A conexão caiu.')
  expect(text()).toContain('Não encontrei fotos/a.jpg neste PC.')

  await act(() => actor.click('Gerar outro código'))
  expect(text()).not.toContain('Não encontrei')

  resendFiles.mockRejectedValueOnce(new Error('não encontrei fotos/a.jpg neste PC'))
  await act(() => actor.click('Gerar outro código'))
  await act(() => actor.click('Fechar'))
  await transfers()
  expect(text()).toContain('Solte arquivos ou pastas aqui')
  expect(text()).not.toContain('Não encontrei')
})

it('goes from a stopped receive to typing another code', async () => {
  await transfers({ ...receiving, stage: 'failed', error: 'a conexão caiu' })
  await act(() => actor.click('Receber'))
  await act(() => actor.click('Digitar outro código'))
  expect(requests.dismissTransfer).toHaveBeenCalledWith('t2')
  await transfers()
  expect(document.activeElement).toBe(document.querySelector('input'))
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

it('answers, cancels and closes the transfer on screen', async () => {
  await transfers(sending, receiving)
  await act(() => actor.click('Cancelar'))
  expect(requests.cancelTransfer).toHaveBeenCalledWith('t1')

  await act(() => actor.click('Receber'))
  await act(() => actor.click('Recusar'))
  expect(requests.declineTransfer).toHaveBeenCalledWith('t2')
  expect(shownToast()?.text).toBe('Pedido recusado')

  await transfers({ ...receiving, stage: 'done', dir: '/home/rafa/Downloads/Shade', saved: ['a.txt'] })
  expect(text()).toContain('Salvo em Downloads/Shade/a.txt')
  await act(() => actor.click('Receber outro'))
  expect(requests.dismissTransfer).toHaveBeenCalledWith('t2')
})

it('shows where a failed transfer stopped and why', async () => {
  const progress = { done: 15, total: 30 }
  await transfers({ ...sending, stage: 'failed', error: 'a conexão caiu', progress })
  expect(text()).toContain('Parou em 50%')
  expect(text()).toContain('A conexão caiu.')
  await act(() => actor.click('Fechar'))
  expect(requests.dismissTransfer).toHaveBeenCalledWith('t1')
})

it('shows the speed of what is moving', async () => {
  vi.useFakeTimers()
  try {
    act(() => root.unmount())
    root = createRoot(document.body.appendChild(document.createElement('div')))
    await act(async () => root.render(<App />))
    const MB = 1024 * 1024
    for (let i = 0; i <= 20; i++) {
      const progress = { done: i * MB, total: 100 * MB }
      await transfers({ ...sending, stage: 'moving', peer: 'Lia', progress })
      await act(() => vi.advanceTimersByTimeAsync(200))
    }
    expect(text()).toMatch(/20,0 MB de 100 MB · [45],\d\d MB\/s/)
  } finally {
    vi.useRealTimers()
  }
})

it.each([
  ['no_service', 'O serviço do Shade não está respondendo neste PC'],
  ['unavailable', 'Este servidor está sem salas'],
] as const)('says why it cannot transfer: %s', async (network, says) => {
  vi.useFakeTimers()
  await act(async () => actor.emit('state', { ...signedIn, network: { state: network } }))
  await act(async () => vi.advanceTimersByTime(5000))
  expect(text()).toContain(says)
  await drop()
  expect(sendFiles).not.toHaveBeenCalled()
})
