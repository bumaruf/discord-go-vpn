// @vitest-environment jsdom
import { Resvg } from '@resvg/resvg-js'
import jsQR from 'jsqr'
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { renderToStaticMarkup } from 'react-dom/server'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import loginLinks from '../../../../../testdata/contracts/login-qr-link.json'
import { api } from '../api'
import { LoginQR, LoginQRDialog } from './LoginQRDialog'

const g = globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
g.IS_REACT_ACT_ENVIRONMENT = true

function draw(text: string) {
  const svg = renderToStaticMarkup(<LoginQR text={text} />)
  return { svg, side: Number(svg.match(/width="(\d+)"/)![1]) }
}

/** What a reader makes of the QR drawn on the dialog's dark surface, width pixels wide. */
function read(text: string, width: number, { blur = 0, turn = 0, glare = 0 } = {}): string | undefined {
  const { svg, side } = draw(text)
  const scale = width / side
  const canvas = width * 1.6
  const scene = `<svg xmlns="http://www.w3.org/2000/svg" width="${canvas}" height="${canvas}">
    <defs><filter id="blur"><feGaussianBlur stdDeviation="${blur || 0.001}"/></filter></defs>
    <rect width="100%" height="100%" fill="#0b0b0b"/>
    <g filter="url(#blur)"><g transform="rotate(${turn} ${canvas / 2} ${canvas / 2}) translate(${width * 0.3} ${width * 0.3}) scale(${scale})">
      ${svg}<circle cx="${side * 0.7}" cy="${side * 0.4}" r="${side * glare}" fill="#fff"/>
    </g></g></svg>`
  const image = new Resvg(scene).render()
  return jsQR(new Uint8ClampedArray(image.pixels), image.width, image.height)?.data
}

describe('the login QR with the mark over it', () => {
  const { link } = loginLinks[0]
  const { svg, side } = draw(link)

  it.each(loginLinks)('reads back as the link of $server', ({ link }) => {
    expect(read(link, side)).toBe(link)
  })

  it('covers the middle with the mark', () => {
    const middle = new Resvg(`<svg xmlns="http://www.w3.org/2000/svg" width="${side}" height="${side}">${svg}</svg>`).render()
    const lightness = (x: number, y: number) => middle.pixels[4 * (y * side + x)]
    const center = Math.floor(side / 2)
    expect([-19, -6, 6, 19].map((dx) => lightness(center + dx, center) > 128)).toEqual([false, false, true, false])
  })

  it('reads small, blurred, turned and partly hidden by glare', () => {
    expect(read(link, side / 2)).toBe(link)
    expect(read(link, side, { blur: 1.2 })).toBe(link)
    expect(read(link, (side * 3) / 4, { blur: 1, turn: 12 })).toBe(link)
    expect(read(link, side, { glare: 0.09 })).toBe(link)
  })

  it('has whole-pixel modules and the four white ones around them the standard asks for', () => {
    const [x, , modules] = svg.match(/viewBox="([^"]+)"/)![1].split(' ').map(Number)
    expect(x).toBe(-4)
    expect(side % modules).toBe(0)
  })
})

describe('LoginQRDialog', () => {
  let root: Root
  const askedAt = Date.parse('2026-12-21T12:00:00Z')
  const inTwoMinutes = () => new Date(Date.now() + 120_000).toISOString()

  beforeEach(() => {
    vi.useFakeTimers({ now: askedAt })
    root = createRoot(document.body.appendChild(document.createElement('div')))
  })
  afterEach(() => {
    act(() => root.unmount())
    document.body.replaceChildren()
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  const open = () => act(async () => root.render(<LoginQRDialog server="https://shade.exemplo.com" onClose={() => {}} />))
  const pass = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms))
  const text = () => document.querySelector('[role="dialog"]')!.textContent
  const qr = () => document.querySelector('[aria-label="QR de entrada"]')
  const button = (name: string) => [...document.querySelectorAll('button')].find((b) => b.textContent === name)

  it('says it is generating until the QR comes, then the time left', async () => {
    let answer = (_: { code: string; expires_at: string }) => {}
    vi.spyOn(api, 'createLoginQR').mockReturnValue(new Promise((resolve) => (answer = resolve)))
    await open()
    expect(text()).toContain('Gerando o QR…')
    expect(qr()).toBeNull()
    expect([...document.querySelectorAll('ol li')].map((li) => li.textContent)).toEqual([
      '1Abra o Shade no Android',
      '2Toque em Ler QR do PC',
      '3Aponte a câmera para o código',
    ])

    await act(async () => answer({ code: 'um', expires_at: inTwoMinutes() }))
    expect(text()).not.toContain('Gerando')
    expect(qr()).not.toBeNull()
    await pass(5_000)
    expect(text()).toContain('Vale por mais 1:55')
  })

  it('changes the QR by itself when it expires', async () => {
    let n = 0
    const create = vi.spyOn(api, 'createLoginQR').mockImplementation(async () => ({ code: `c${++n}`, expires_at: inTwoMinutes() }))
    await open()
    const first = qr()!.innerHTML
    await pass(118_000)
    expect(create).toHaveBeenCalledTimes(1)
    await pass(3_000)
    expect(create).toHaveBeenCalledTimes(2)
    expect(qr()!.innerHTML).not.toBe(first)
    expect(text()).toContain('Vale por mais 2:00')
  })

  it('hides the expired QR until the next one', async () => {
    vi.spyOn(api, 'createLoginQR').mockResolvedValue({ code: 'um', expires_at: new Date(askedAt + 5_000).toISOString() })
    await open()
    expect(qr()!.parentElement!.className).not.toContain('blur')
    await pass(6_000)
    expect(text()).toContain('Gerando outro QR…')
    expect(qr()!.parentElement!.className).toContain('blur')
  })

  it('takes the expired QR away when the next one fails', async () => {
    const create = vi.spyOn(api, 'createLoginQR').mockResolvedValueOnce({ code: 'um', expires_at: inTwoMinutes() })
    await open()
    create.mockRejectedValue(new Error('sem resposta do servidor'))
    await pass(121_000)
    expect(qr()).toBeNull()
    expect(button('Tentar de novo')).toBeDefined()
  })

  it('shows why there is no QR and asks again when told to', async () => {
    const create = vi.spyOn(api, 'createLoginQR').mockRejectedValueOnce(new Error('sem resposta do servidor'))
    await open()
    expect(document.querySelector('[role="alert"]')!.textContent).toContain('Sem resposta do servidor.')
    expect(qr()).toBeNull()

    create.mockResolvedValue({ code: 'dois', expires_at: inTwoMinutes() })
    await act(async () => button('Tentar de novo')!.click())
    expect(document.querySelector('[role="alert"]')).toBeNull()
    expect(qr()).not.toBeNull()
  })
})
