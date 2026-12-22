// @vitest-environment jsdom
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { actor } from '../../dev/actor'
import { sampleApi, signedIn } from '../../dev/samples'
import { api, type ShareLink } from '../api'
import { App } from '../App'
import { shownToast } from '../components/toast'

vi.mock('@wailsio/runtime', () => import('../../dev/runtime'))

const g = globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
g.IS_REACT_ACT_ENVIRONMENT = true
Element.prototype.scrollIntoView = () => {}

const ready: ShareLink = {
  stage: 'ready', url: 'https://shade.exemplo.com/share#abc.def', expires_at: '2026-12-23T18:00:00Z', name: 'trailer.mp4', size: 1000, sent: 0,
}
const pickFiles = vi.fn(async (): Promise<string[]> => [])
const startShareLink = vi.fn(async (_: string[]) => {})
const closeShareLink = vi.fn(async () => {})
const copyText = vi.fn(async (_: string) => true)
let root: Root

async function open(state = signedIn) {
  Object.assign(api, sampleApi, {
    state: async () => state,
    reopenedScreen: async () => JSON.stringify({ name: 'transfers' }),
    pickFiles, startShareLink, closeShareLink, copyText,
  })
  root = createRoot(document.body.appendChild(document.createElement('div')))
  await act(async () => root.render(<App />))
}
beforeEach(() => {
  for (const f of [pickFiles, startShareLink, closeShareLink, copyText]) f.mockClear()
  pickFiles.mockResolvedValue([])
})
afterEach(() => {
  act(() => root.unmount())
  document.body.replaceChildren()
})

const text = () => document.body.textContent
const share = (link: ShareLink | null) => act(async () => actor.emit('share_link', link))

const trailer = ['/home/rafa/trailer.mp4']
const drop = (paths: string[]) => act(async () => actor.emit('files_dropped', paths))

it('makes a link of what is picked, and nothing when the person cancels', async () => {
  await open()
  expect(text()).toContain('Experimental')
  await act(() => actor.click('Escolher arquivos'))
  expect(startShareLink).not.toHaveBeenCalled()
  pickFiles.mockResolvedValue(['/home/rafa/a.txt', '/home/rafa/b.txt'])
  await act(() => actor.click('Escolher arquivos'))
  expect(startShareLink.mock.calls).toEqual([[['/home/rafa/a.txt', '/home/rafa/b.txt']]])
})

it('makes a link of what is dropped, while it has none', async () => {
  await open()
  let started = () => {}
  startShareLink.mockReturnValueOnce(new Promise((resolve) => (started = resolve)))
  await drop(['/home/rafa/fotos'])
  expect(startShareLink.mock.calls).toEqual([[['/home/rafa/fotos']]])
  expect(text()).toContain('Preparando…')
  await act(() => actor.click('Início'))
  await act(() => actor.click('Enviar arquivo'))
  expect(text()).toContain('Preparando…')
  await drop(trailer)
  await act(async () => started())
  await share(ready)
  await drop(trailer)
  expect(startShareLink).toHaveBeenCalledOnce()

  await share(null)
  await drop(trailer)
  expect(startShareLink).toHaveBeenCalledTimes(2)
})

it.each(['no_service', 'off', 'unavailable'] as const)('works with the room network %s', async (network) => {
  await open({ ...signedIn, network: { state: network } })
  await drop(trailer)
  expect(startShareLink).toHaveBeenCalledOnce()
})

it('says that who receives needs only a browser', async () => {
  await open()
  expect(text()).toContain('Quem recebe só abre o link no navegador e baixa, com ou sem o Shade.')
  expect(text()).not.toMatch(/Receber|código/i)
})

it('says why a link did not start', async () => {
  await open()
  startShareLink.mockRejectedValueOnce(new Error('não há arquivos para enviar'))
  await drop(['/home/rafa/vazia'])
  expect(text()).toContain('Não há arquivos para enviar.')
  pickFiles.mockRejectedValueOnce(new Error('o seletor não abriu'))
  await act(() => actor.click('Escolher arquivos'))
  expect(text()).toContain('O seletor não abriu.')
})

it('names the file that changed and stops offering its link', async () => {
  await open()
  await share({
    ...ready, name: 'fotos.zip', files: 2,
    last: { outcome: 'file_changed', changed: 'fotos/b.txt', bytes: 1, seconds: 1, public_address: true, system: 'linux' },
  })
  expect(text()).toContain('fotos/b.txt não é mais o mesmo neste PC')
  expect(text()).not.toContain(ready.url)
  await act(() => actor.click('Copiar detalhes'))
  expect(copyText.mock.calls[0][0]).not.toContain('b.txt')
})

it('shows what goes in a .zip', async () => {
  await open()
  await share({ ...ready, name: 'fotos.zip', files: 312, size: 1024 })
  expect(text()).toContain('fotos.zip')
  expect(text()).toContain('.zip com 312 arquivos · 1,00 kB')
})

it('copies the link and tells what both sides should know', async () => {
  await open()
  await share(ready)
  await act(() => actor.click('Copiar link'))
  expect(copyText).toHaveBeenCalledWith(ready.url)
  expect(text()).toContain('Deixe o Shade aberto')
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
  expect(text()).toContain('Chegou inteiro')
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
  expect(text()).toContain('Envio cancelado')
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
