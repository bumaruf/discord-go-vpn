import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { shownToast, toast, toastMs } from './toast'

beforeEach(() => void vi.useFakeTimers())
afterEach(() => {
  vi.runAllTimers()
  vi.useRealTimers()
})

it('shows a text for a moment', () => {
  toast('Código copiado')
  expect(shownToast()?.text).toBe('Código copiado')
  vi.advanceTimersByTime(toastMs)
  expect(shownToast()).toBeNull()
})

it('replaces the one on screen and gives the new one its whole time', () => {
  toast('Código copiado')
  vi.advanceTimersByTime(toastMs - 1)
  toast('Nome salvo')
  vi.advanceTimersByTime(toastMs - 1)
  expect(shownToast()?.text).toBe('Nome salvo')
})

it('is a new toast even with the same text, so it is announced again', () => {
  toast('Código copiado')
  const first = shownToast()?.id
  toast('Código copiado')
  expect(shownToast()?.id).not.toBe(first)
})
