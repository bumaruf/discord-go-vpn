// @vitest-environment jsdom
import { act, StrictMode, useState, type ReactNode } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { Drawer } from './Drawer'
import { Modal } from './Modal'

const g = globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
g.IS_REACT_ACT_ENVIRONMENT = true

let root: Root

beforeEach(() => {
  const host = document.body.appendChild(document.createElement('div'))
  root = createRoot(host)
})
afterEach(() => {
  act(() => root.unmount())
  document.body.replaceChildren()
})

const button = (name: string) =>
  [...document.querySelectorAll('button')].find((b) => (b.getAttribute('aria-label') ?? b.textContent) === name)!
const dialog = () => document.querySelector('[role="dialog"]')
const press = (key: string, shiftKey = false) =>
  act(() => {
    // As WebKitGTK sends Shift+Tab.
    const named = shiftKey && key === 'Tab' ? 'Unidentified' : key
    document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: named, code: key, shiftKey, bubbles: true, cancelable: true }))
  })

function Page({ dialog }: { dialog: (close: () => void) => ReactNode }) {
  const [open, setOpen] = useState(false)
  return (
    <>
      <button onClick={() => setOpen(true)}>Abrir</button>
      {open && dialog(() => setOpen(false))}
    </>
  )
}

function open(render: (close: () => void) => ReactNode) {
  act(() =>
    root.render(
      <StrictMode>
        <Page dialog={render} />
      </StrictMode>,
    ),
  )
  button('Abrir').focus()
  act(() => button('Abrir').click())
}

const kinds: [string, (close: () => void, children: ReactNode) => ReactNode][] = [
  ['Modal', (close, children) => <Modal title="Criar sala" onClose={close}>{children}</Modal>],
  ['Drawer', (close, children) => <Drawer title="Gerenciar" onClose={close}>{children}</Drawer>],
]

describe.each(kinds)('%s', (_, render) => {
  it('takes the focus, and closing with Esc gives it back to the opener', () => {
    open((close) => render(close, <button>Salvar</button>))
    expect(dialog()!.contains(document.activeElement)).toBe(true)
    press('Escape')
    expect(dialog()).toBeNull()
    expect(document.activeElement).toBe(button('Abrir'))
  })

  it('gives the focus to the field that asks for it', () => {
    open((close) => render(close, <input autoFocus />))
    expect(document.activeElement).toBe(document.querySelector('input'))
    act(() => button('Fechar').click())
    expect(document.activeElement).toBe(button('Abrir'))
  })

  it('keeps Tab inside, both ways', () => {
    open((close) => render(close, <button>Salvar</button>))
    const inside = [...dialog()!.querySelectorAll('button')]
    inside.at(-1)!.focus()
    press('Tab')
    expect(document.activeElement).toBe(inside[0])
    press('Tab', true)
    expect(document.activeElement).toBe(inside.at(-1))
  })

  it('still holds the keyboard when the focused button goes away', () => {
    function Confirm() {
      const [asking, setAsking] = useState(false)
      return asking ? <button>Confirmar</button> : <button key="ask" onClick={() => setAsking(true)}>Tirar</button>
    }
    open((close) => render(close, <Confirm />))
    button('Tirar').focus()
    act(() => button('Tirar').click())
    expect(document.activeElement).toBe(document.body)
    press('Tab')
    expect(dialog()!.contains(document.activeElement)).toBe(true)
    press('Escape')
    expect(dialog()).toBeNull()
  })

  it('leaves Esc to a control that used it', () => {
    open((close) => render(close, <button onKeyDown={(e) => e.preventDefault()}>Salvar</button>))
    button('Salvar').focus()
    press('Escape')
    expect(dialog()).not.toBeNull()
  })

  it('closes on a click outside, not inside', () => {
    open((close) => render(close, <button>Salvar</button>))
    const pressOn = (el: Element) => {
      const e = new MouseEvent('mousedown', { bubbles: true, cancelable: true })
      act(() => void el.dispatchEvent(e))
      return e
    }
    pressOn(button('Salvar'))
    expect(dialog()).not.toBeNull()
    const outside = pressOn(dialog()!.parentElement!)
    expect(dialog()).toBeNull()
    expect(document.activeElement).toBe(button('Abrir'))
    // The browser would move the focus to the page after the handler; jsdom doesn't.
    expect(outside.defaultPrevented).toBe(true)
  })
})
