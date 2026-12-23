const texts = 'input:not([type=checkbox], [type=radio], [type=button]), textarea'

/**
 * Tells report, at each change, whether the page holds something the person would lose with it: a
 * text that differs from when they got to its field, or an open dialog. Returns what stops it.
 */
export function watchEditing(report: (editing: boolean) => void): () => void {
  const off = new AbortController()
  const before = new Map<HTMLInputElement, string>()
  let last = false

  const check = () => {
    for (const field of before.keys()) if (!field.isConnected) before.delete(field)
    const typed = [...before].some(([field, value]) => field.value !== '' && field.value !== value)
    const editing = typed || document.querySelector('[role="dialog"]') !== null
    if (editing !== last) report((last = editing))
  }
  const keep = (e: Event) => {
    const field = e.target as HTMLInputElement
    if (field.matches?.(texts) && !before.has(field)) before.set(field, field.value)
  }
  document.addEventListener('focusin', keep, { capture: true, signal: off.signal })
  // Later than the page's own handlers, which may clear the field.
  for (const type of ['input', 'click', 'keyup']) document.addEventListener(type, () => setTimeout(check), { signal: off.signal })
  const changes = new MutationObserver(check)
  changes.observe(document.body, { childList: true, subtree: true })

  return () => {
    off.abort()
    changes.disconnect()
  }
}
