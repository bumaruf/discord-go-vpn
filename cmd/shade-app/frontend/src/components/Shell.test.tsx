// @vitest-environment jsdom
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { rooms, signedIn } from '../../dev/samples'
import { api } from '../api'
import type { Screen } from '../App'
import { Shell } from './Shell'
import { toast } from './toast'
import { Toasts } from './Toasts'

const g = globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
g.IS_REACT_ACT_ENVIRONMENT = true

let root: Root
const go = vi.fn<(s: Screen) => void>()

beforeEach(() => {
  root = createRoot(document.body.appendChild(document.createElement('div')))
  act(() =>
    root.render(
      <Shell state={signedIn} rooms={rooms} section="rooms" go={go}>
        <button>Na tela</button>
      </Shell>,
    ),
  )
})
afterEach(() => {
  act(() => root.unmount())
  document.body.replaceChildren()
  vi.restoreAllMocks()
  go.mockReset()
})

const account = () => document.querySelector<HTMLElement>('[aria-haspopup="menu"]')!
const menu = () => document.querySelector('[role="menu"]')
const item = (name: string) => [...document.querySelectorAll<HTMLElement>('[role="menuitem"]')].find((i) => i.textContent === name)!
const press = (key: string) =>
  act(() => {
    document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }))
  })
const click = (el: HTMLElement) => act(() => el.click())

describe('the tabs', () => {
  const tabs = () => [...document.querySelectorAll<HTMLElement>('nav button')]

  it('are three, with the rooms that have someone online and the section on screen', () => {
    expect(tabs().map((t) => t.textContent)).toEqual(['Início', 'Salas2, 2 salas com gente online', 'Arquivos'])
    expect(tabs().filter((t) => t.getAttribute('aria-current') === 'page')).toEqual([tabs()[1]])
  })

  it('go to their screens', () => {
    tabs().forEach(click)
    expect(go.mock.calls).toEqual([[{ name: 'home' }], [{ name: 'rooms' }], [{ name: 'transfers' }]])
  })
})

describe('the account menu', () => {
  beforeEach(() => {
    account().focus()
    click(account())
  })

  it('takes the focus and goes round with the arrows', () => {
    expect(document.activeElement).toBe(item('Entrar no celular'))
    press('ArrowDown')
    expect(document.activeElement).toBe(item('Configurações'))
    press('End')
    expect(document.activeElement).toBe(item('Sair da conta'))
    press('ArrowDown')
    expect(document.activeElement).toBe(item('Entrar no celular'))
    press('ArrowUp')
    expect(document.activeElement).toBe(item('Sair da conta'))
  })

  it('closes with Esc and gives the focus back', () => {
    press('Escape')
    expect(menu()).toBeNull()
    expect(document.activeElement).toBe(account())
  })

  it('opens from the keyboard at either end', () => {
    press('Escape')
    press('ArrowUp')
    expect(document.activeElement).toBe(item('Sair da conta'))
    press('Escape')
    press('ArrowDown')
    expect(document.activeElement).toBe(item('Entrar no celular'))
  })

  it('closes on Tab, which goes on from its button', () => {
    press('Tab')
    expect(menu()).toBeNull()
    expect(document.activeElement).toBe(account())
  })

  it('closes on a click outside, and on its own button', () => {
    act(() => void document.querySelector('main')!.dispatchEvent(new MouseEvent('mousedown', { bubbles: true })))
    expect(menu()).toBeNull()
    click(account())
    expect(menu()).not.toBeNull()
    click(account())
    expect(menu()).toBeNull()
  })

  it('keeps the keyboard when the name is pressed', () => {
    const e = new MouseEvent('mousedown', { bubbles: true, cancelable: true })
    act(() => void menu()!.previousElementSibling!.dispatchEvent(e))
    expect(menu()).not.toBeNull()
    // The browser would move the focus to the page after the handler; jsdom doesn't.
    expect(e.defaultPrevented).toBe(true)
  })

  it('opens the settings', () => {
    click(item('Configurações'))
    expect(go).toHaveBeenCalledExactlyOnceWith({ name: 'settings' })
    expect(menu()).toBeNull()
    expect(document.activeElement).toBe(account())
  })

  it('opens the QR window, which gives the focus back when it closes', async () => {
    vi.spyOn(api, 'createLoginQR').mockResolvedValue({ code: 'abc', expires_at: new Date(Date.now() + 60_000).toISOString() })
    await act(async () => item('Entrar no celular').click())
    expect(menu()).toBeNull()
    expect(document.querySelector('[role="dialog"]')!.textContent).toContain('Entrar no celular')
    press('Escape')
    expect(document.querySelector('[role="dialog"]')).toBeNull()
    expect(document.activeElement).toBe(account())
  })

  it('signs out', () => {
    const logout = vi.spyOn(api, 'logout').mockResolvedValue()
    click(item('Sair da conta'))
    expect(logout).toHaveBeenCalledOnce()
  })
})

it('announces a toast in a region that was already there', () => {
  const host = document.body.appendChild(document.createElement('div'))
  const toasts = createRoot(host)
  act(() => toasts.render(<Toasts />))
  const region = host.querySelector('[aria-live="polite"]')!
  expect(region.textContent).toBe('')
  act(() => toast('Convite copiado'))
  expect(region.isConnected).toBe(true)
  expect(region.textContent).toBe('Convite copiado')
  act(() => toasts.unmount())
})
