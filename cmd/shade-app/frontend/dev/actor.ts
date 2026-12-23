import { hover } from './hover'
import { emit } from './runtime'

const patienceMs = 2000

async function until<T>(what: string, find: () => T | undefined): Promise<T> {
  for (const start = Date.now(); Date.now() - start < patienceMs; ) {
    const found = find()
    if (found) return found
    await new Promise((resolve) => setTimeout(resolve, 20))
  }
  throw new Error(`no ${what} on this board`)
}

const nameOf = (el: Element) => {
  const label = document.getElementById(el.getAttribute('aria-labelledby') ?? '')
  return (el.getAttribute('aria-label') ?? (label ?? el).textContent ?? '').trim()
}

/** Uses the screen like a person would, waiting for each thing to be there. */
export const actor = {
  async click(name: string) {
    const el = await until(`button "${name}"`, () =>
      [...document.querySelectorAll<HTMLElement>('button, a, [role]')].find((b) => nameOf(b) === name),
    )
    el.focus()
    el.click()
  },
  /** Puts the keyboard on what can be focused without being a control. */
  async focus(text: string) {
    const el = await until(`"${text}" to focus`, () =>
      [...document.querySelectorAll<HTMLElement>('[tabindex="0"]')].find((e) => e.textContent?.trim() === text),
    )
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab' }))
    el.focus()
  },
  /** Moves the pointer over the first thing with this name or text. */
  async hover(name: string) {
    const named = (el: Element) => nameOf(el) === name
    hover(await until(`"${name}" to point at`, () => [...document.querySelectorAll('#root *')].find((el) => named(el) && ![...el.children].some(named))))
  },
  async fill(label: string, text: string) {
    const input = await until(`field "${label}"`, () =>
      [...document.querySelectorAll('input')].find((i) =>
        [...(i.labels ?? [])].some((l) => l.textContent?.trim().startsWith(label)),
      ),
    )
    // React ignores a value set on the node itself.
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(input, text)
    input.dispatchEvent(new Event('input', { bubbles: true }))
  },
  /** Presses keys one by one in what has the focus: 'K', 'Backspace', 'ArrowLeft'. */
  async press(...keys: string[]) {
    const pause = () => new Promise((resolve) => setTimeout(resolve, 0))
    await until('field with the focus', () => (document.activeElement?.tagName === 'INPUT' ? document.activeElement : undefined))
    for (const key of keys) {
      document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }))
      await pause()
    }
  },
  /** Sends an event as the Go side does: actor.emit('state', {...}). */
  emit,
}

export type Actor = typeof actor
