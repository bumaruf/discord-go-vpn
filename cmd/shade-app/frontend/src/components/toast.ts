export type Toast = { id: number; text: string; kind: 'done' | 'news' }

export const toastMs = 2600

let shown: Toast | null = null
let last = 0
let timer: ReturnType<typeof setTimeout> | undefined
const listeners = new Set<() => void>()

function show(next: Toast | null) {
  shown = next
  listeners.forEach((fn) => fn())
}

/**
 * Confirms, for a moment, what the person just did: "Código copiado"; or, as news, what happened
 * without them. Errors stay in their control.
 */
export function toast(text: string, kind: Toast['kind'] = 'done') {
  clearTimeout(timer)
  show({ id: ++last, text, kind })
  timer = setTimeout(() => show(null), toastMs)
}

export const shownToast = () => shown

export function onToast(fn: () => void): () => void {
  listeners.add(fn)
  return () => listeners.delete(fn)
}
