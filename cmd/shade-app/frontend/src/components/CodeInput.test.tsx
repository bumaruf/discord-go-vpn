// @vitest-environment jsdom
import { act, useState } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { actor } from '../../dev/actor'
import { codeChar } from '../joinRoom'
import { CodeInput } from './CodeInput'

vi.mock('@wailsio/runtime', () => import('../../dev/runtime'))

const g = globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
g.IS_REACT_ACT_ENVIRONMENT = true

let root: Root
const pasted = vi.fn()

function Field() {
  const [value, setValue] = useState('')
  return <CodeInput label="Código" length={6} splitAt={3} value={value} accept={codeChar} onChange={setValue} onText={pasted} />
}

beforeEach(() => {
  root = createRoot(document.body.appendChild(document.createElement('div')))
  act(() => root.render(<Field />))
})
afterEach(() => {
  act(() => root.unmount())
  document.body.replaceChildren()
  vi.clearAllMocks()
})

const press = (...keys: string[]) => act(() => actor.press(...keys))
const boxes = () => [...document.querySelectorAll<HTMLElement>('span[class*="w-12"]')]
const shown = () => boxes().map((b) => b.textContent || '_').join('')
const current = () => boxes().findIndex((b) => b.dataset.current)

it('starts on the first box, empty', () => {
  expect(document.activeElement).toBe(document.querySelector('input'))
  expect(shown()).toBe('______')
  expect(current()).toBe(0)
})

it('moves on as it is typed, in upper case, past what no code has', async () => {
  await press('k', '7', '0', ' ', '-', 'q')
  expect(shown()).toBe('K7Q___')
  expect(current()).toBe(3)
})

it('goes back with Backspace, and into the box before an empty one', async () => {
  await press(...'K7Q4MX', 'Backspace')
  expect(shown()).toBe('K7Q4M_')
  expect(current()).toBe(5)
  await press('Backspace')
  expect(shown()).toBe('K7Q4__')
  expect(current()).toBe(4)
})

it('corrects a character in the middle without moving the others', async () => {
  await press(...'K7Q4MX', 'ArrowLeft', 'ArrowLeft', 'ArrowLeft', 'P')
  expect(shown()).toBe('K7P4MX')
  expect(current()).toBe(3)
  await press('Home', 'Backspace')
  expect(shown()).toBe('_7P4MX')
})

it('never leaves an arrow past what was typed', async () => {
  await press('K', 'ArrowRight', 'ArrowRight')
  expect(current()).toBe(1)
})

it('hands over a paste whole, and copies the code with its dash', async () => {
  const clipboard = (type: string, clipboardData: object) =>
    act(async () => {
      const e = new Event(type, { bubbles: true, cancelable: true })
      document.activeElement!.dispatchEvent(Object.assign(e, { clipboardData }))
    })
  await clipboard('paste', { getData: () => ' o código é K7Q-4MX ' })
  expect(pasted).toHaveBeenCalledWith(' o código é K7Q-4MX ')
  await press(...'K7Q4MX')
  const setData = vi.fn()
  await clipboard('copy', { setData })
  expect(setData).toHaveBeenCalledWith('text/plain', 'K7Q-4MX')
})

it('erases the whole code with Ctrl+Backspace and with a cut', async () => {
  const input = document.querySelector('input')!
  await press(...'K7Q4')
  await act(async () => void input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Backspace', ctrlKey: true, bubbles: true, cancelable: true })))
  expect(shown()).toBe('______')
  await press(...'K7Q4')
  const setData = vi.fn()
  await act(async () => void input.dispatchEvent(Object.assign(new Event('cut', { bubbles: true, cancelable: true }), { clipboardData: { setData } })))
  expect(setData).toHaveBeenCalledWith('text/plain', 'K7Q-4')
  expect(shown()).toBe('______')
  expect(pasted).not.toHaveBeenCalled()
})

it('is one field to a screen reader', () => {
  expect(document.querySelectorAll('input')).toHaveLength(1)
  expect(document.querySelector('label')!.textContent).toBe('Código')
  expect(boxes().every((b) => b.getAttribute('aria-hidden') === 'true')).toBe(true)
})
