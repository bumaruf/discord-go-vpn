// @vitest-environment jsdom
import { act, type ReactNode } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, expect, it, vi } from 'vitest'
import { hover, unhover } from '../../dev/hover'
import { IconButton } from './Button'
import { CutText, Tip } from './Tip'

const g = globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
g.IS_REACT_ACT_ENVIRONMENT = true

let root: Root
afterEach(() => {
  act(() => root.unmount())
  document.body.replaceChildren()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

async function show(node: ReactNode) {
  root = createRoot(document.body.appendChild(document.createElement('div')))
  await act(async () => root.render(node))
  return document.querySelector<HTMLElement>('#it')!
}
const tip = () => document.querySelector<HTMLElement>('[role="tooltip"]')
const press = (key: string) => act(async () => void document.body.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true })))
const width = (el: HTMLElement, { text, box }: { text: number; box: number }) => {
  vi.spyOn(el, 'scrollWidth', 'get').mockReturnValue(text)
  vi.spyOn(el, 'clientWidth', 'get').mockReturnValue(box)
}

it('names an icon-only button under the pointer and with the keyboard, until it is used', async () => {
  const use = vi.fn()
  const button = await show(<IconButton id="it" label="Gerenciar a sala" onClick={use} />)
  expect(button.getAttribute('aria-label')).toBe('Gerenciar a sala')
  expect(button.title).toBe('')

  await act(async () => hover(button))
  expect(tip()!.textContent).toBe('Gerenciar a sala')
  await act(async () => button.click())
  expect(use).toHaveBeenCalledOnce()
  expect(tip()).toBeNull()
  await act(async () => hover(button))
  expect(tip()).toBeNull()

  await act(async () => unhover(button))
  await act(async () => hover(button))
  expect(tip()).not.toBeNull()
  await act(async () => unhover(button))
  expect(tip()).toBeNull()

  await act(async () => button.focus())
  expect(tip()!.textContent).toBe('Gerenciar a sala')
  await act(async () => button.click())
  expect(tip()).toBeNull()
})

it('comes with the focus only when Tab brought it, not when a closing dialog gives it back', async () => {
  const button = await show(<IconButton id="it" label="Gerenciar a sala" />)
  const focusAfter = async (use: () => unknown) => {
    await act(async () => {
      button.blur()
      await use()
      button.focus()
    })
    return tip()
  }
  expect(await focusAfter(() => document.body.dispatchEvent(new MouseEvent('pointerdown', { bubbles: true })))).toBeNull()
  expect(await focusAfter(() => press('Escape'))).toBeNull()
  expect(await focusAfter(() => press('Tab'))).not.toBeNull()
})

it('needs the pointer to move, not to be there when the button comes', async () => {
  const button = await show(<IconButton id="it" label="Fechar" />)
  await act(async () => void button.dispatchEvent(new MouseEvent('pointerover', { bubbles: true })))
  expect(tip()).toBeNull()
  await act(async () => hover(button))
  expect(tip()).not.toBeNull()
})

it('goes away with Esc', async () => {
  const button = await show(<IconButton id="it" label="Copiar" />)
  await act(async () => hover(button))
  await press('a')
  expect(tip()).not.toBeNull()
  await press('Escape')
  expect(tip()).toBeNull()
})

it('keeps an explanation through a click', async () => {
  await show(<Tip text="Na mesma rede">rede local</Tip>)
  const text = document.querySelector<HTMLElement>('[tabindex="0"]')!
  await act(async () => hover(text))
  await act(async () => text.click())
  expect(tip()!.textContent).toBe('Na mesma rede')
  expect(text.getAttribute('aria-describedby')).toBe(tip()!.id)
})

it('shows a text whole only when it was cut', async () => {
  const text = await show(<CutText id="it">Campeonato de sexta à noite</CutText>)
  expect(text.title).toBe('')
  width(text, { text: 100, box: 100 })
  await act(async () => hover(text))
  expect(tip()).toBeNull()
  await act(async () => unhover(text))

  width(text, { text: 240, box: 100 })
  await act(async () => hover(text))
  expect(tip()!.textContent).toBe('Campeonato de sexta à noite')
})

it('goes above what it explains when it does not fit below', async () => {
  const button = await show(<IconButton id="it" label="Copiar" />)
  vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockReturnValue(180)
  vi.stubGlobal('innerHeight', 464)
  const at = vi.spyOn(button, 'getBoundingClientRect')
  for (const [y, top] of [[100, '142px'], [250, '64px']] as const) {
    at.mockReturnValue(new DOMRect(10, y, 36, 36))
    await act(async () => hover(button))
    expect(tip()!.style.top).toBe(top)
    await act(async () => unhover(button))
  }
})

it('grows from the nearest side of the window', async () => {
  const button = await show(<IconButton id="it" label="Copiar" />)
  vi.spyOn(document.documentElement, 'clientWidth', 'get').mockReturnValue(880)
  const at = vi.spyOn(button, 'getBoundingClientRect')

  at.mockReturnValue(new DOMRect(10, 100, 36, 36))
  await act(async () => hover(button))
  expect(tip()!.style.left).toBe('10px')
  expect(tip()!.style.right).toBe('')
  await act(async () => unhover(button))

  at.mockReturnValue(new DOMRect(830, 100, 36, 36))
  await act(async () => hover(button))
  expect(tip()!.style.right).toBe('14px')
  expect(tip()!.style.left).toBe('')
})
