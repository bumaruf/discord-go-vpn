// @vitest-environment jsdom
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { actor } from '../../dev/actor'
import { sampleApi, signedIn } from '../../dev/samples'
import { api, type ShareLink, type Transfer } from '../api'
import { App } from '../App'
import { shownToast } from '../components/toast'

vi.mock('@wailsio/runtime', () => import('../../dev/runtime'))

const g = globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
g.IS_REACT_ACT_ENVIRONMENT = true
Element.prototype.scrollIntoView = () => {}

const ready: ShareLink = {
  stage: 'ready', url: 'https://shade.exemplo.com/share#abc.def', expires_at: '2026-12-23T18:00:00Z', name: 'trailer.mp4', size: 1000, sent: 0,
}
const pickFile = vi.fn(async () => '')
const startShareLink = vi.fn(async (_: string) => {})
const closeShareLink = vi.fn(async () => {})
const copyText = vi.fn(async (_: string) => true)
let root: Root

async function open(state = signedIn) {
  Object.assign(api, sampleApi, {
    state: async () => state,
    reopenedScreen: async () => JSON.stringify({ name: 'transfers' }),
    pickFile, startShareLink, closeShareLink, copyText,
  })
  root = createRoot(document.body.appendChild(document.createElement('div')))
  await act(async () => root.render(<App />))
}
beforeEach(() => {
  for (const f of [pickFile, startShareLink, closeShareLink, copyText]) f.mockClear()
  pickFile.mockResolvedValue('')
})
afterEach(() => {
  act(() => root.unmount())
  document.body.replaceChildren()
})

const text = () => document.body.textContent
const share = (link: ShareLink | null) => act(async () => actor.emit('share_link', link))

it('makes a link of the file picked, and nothing when the person cancels', async () => {
  await open()
  expect(text()).toContain('Experimental')
  await act(() => actor.click('Escolher um arquivo'))
  expect(startShareLink).not.toHaveBeenCalled()
  pickFile.mockResolvedValue('/home/rafa/trailer.mp4')
  await act(() => actor.click('Escolher um arquivo'))
  expect(startShareLink).toHaveBeenCalledWith('/home/rafa/trailer.mp4')
})

it('works without the room network or the service', async () => {
  await open({ ...signedIn, network: { state: 'no_service' } })
  pickFile.mockResolvedValue('/home/rafa/trailer.mp4')
  await act(() => actor.click('Escolher um arquivo'))
  expect(startShareLink).toHaveBeenCalledOnce()
})

it('says why a link did not start', async () => {
  await open()
  pickFile.mockResolvedValue('/home/rafa/fotos')
  startShareLink.mockRejectedValueOnce(new Error('por link vai um arquivo só: para pastas, use o código'))
  await act(() => actor.click('Escolher um arquivo'))
  expect(text()).toContain('Por link vai um arquivo só')
})

it('copies the link and tells what both sides should know', async () => {
  await open()
  await share(ready)
  await act(() => actor.click('Copiar link'))
  expect(copyText).toHaveBeenCalledWith(ready.url)
  expect(text()).toContain('Deixe o app aberto')
  expect(text()).toContain('veem o IP um do outro')
  await act(() => actor.click('Encerrar link'))
  expect(closeShareLink).toHaveBeenCalledOnce()
  expect(shownToast()?.text).toBe('Link encerrado')
})

it('follows the download and offers its details after', async () => {
  await open()
  await share({ ...ready, stage: 'opened' })
  expect(text()).toContain('Falta a pessoa clicar em Baixar')
  await share({ ...ready, stage: 'sending', sent: 250 })
  expect(text()).toContain('25%')
  await share({
    ...ready,
    last: { outcome: 'done', bytes: 1000, seconds: 1, connection: 'lan_ipv4', browser: 'Chrome 143, Linux', public_address: true, system: 'linux' },
  })
  expect(text()).toContain('O arquivo chegou inteiro.')
  await act(() => actor.click('Copiar detalhes'))
  const report = copyText.mock.calls[0][0]
  expect(report).toContain('Resultado: chegou inteiro')
  expect(report).not.toContain('trailer')
  expect(report).not.toContain('abc')
})

it('keeps the result of a download the person cancelled', async () => {
  await open()
  await share({
    ...ready, stage: 'ended', url: undefined,
    last: { outcome: 'cancelled', bytes: 250, seconds: 1, connection: 'lan_ipv4', public_address: true, system: 'linux' },
  })
  expect(text()).toContain('Você cancelou o envio')
  await act(() => actor.click('Copiar detalhes'))
  expect(copyText.mock.calls[0][0]).toContain('cancelado por quem envia')
  await act(() => actor.click('Fechar'))
  expect(closeShareLink).toHaveBeenCalledOnce()
})

it('shows the speed while it sends', async () => {
  vi.useFakeTimers({ now: 0, toFake: ['Date', 'setInterval', 'clearInterval'] })
  try {
    await open()
    for (let i = 0; i <= 4; i++) {
      vi.setSystemTime(i * 1000)
      await share({ ...ready, size: 10_485_760, stage: 'sending', sent: i * 1_048_576 })
    }
    await act(async () => vi.advanceTimersByTime(1000))
    expect(text()).toMatch(/4,00 MB de 10,0 MB · [\d,]+ (MB|kB)\/s/)
  } finally {
    vi.useRealTimers()
  }
})

it('shows why the link is over until the person closes it', async () => {
  await open()
  await share({ ...ready, stage: 'failed', url: undefined, error: 'este link não vale mais; gere outro' })
  expect(text()).toContain('Este link não vale mais; gere outro.')
  await act(() => actor.click('Fechar'))
  expect(closeShareLink).toHaveBeenCalledOnce()
})

it('leaves the screen to a transfer by code, but never hides an open link', async () => {
  await open()
  const sending: Transfer = { id: 't1', role: 'sender', stage: 'offered', code: '4827', name: 'fotos', folder: true, files: 3, bytes: 30 }
  await act(async () => actor.emit('transfers', [sending]))
  expect(text()).not.toContain('Enviar por link')
  await share(ready)
  expect(text()).toContain('Enviar por link')
  await act(() => actor.click('Receber'))
  expect(text()).not.toContain('Enviar por link')
})
