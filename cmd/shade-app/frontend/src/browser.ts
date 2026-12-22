import { System } from '@wailsio/runtime'

const withCtrl = new Set(['r', 'p', 'f', 'g', 's', 'o', 'u', 'j', '+', '=', '-', '_', '0'])
const withCtrlShift = new Set(['i', 'j', 'c'])
const alone = new Set(['F3', 'F5', 'F7', 'F12', 'BrowserBack', 'BrowserForward', 'BrowserRefresh', 'BrowserSearch'])
const withAlt = new Set(['ArrowLeft', 'ArrowRight', 'Home'])

/** Whether a key is the browser's (reload, print, find, zoom, history, tools) and not an edit's. */
function isBrowserKey(e: KeyboardEvent): boolean {
  if (alone.has(e.key)) return true
  if (e.altKey) return withAlt.has(e.key)
  if (!e.ctrlKey && !e.metaKey) return false
  const key = e.key.toLowerCase()
  return withCtrl.has(key) || (e.shiftKey && withCtrlShift.has(key))
}

/**
 * Turns off what makes the window a browser: its menu, shortcuts, zoom, history and drags. A build
 * without Wails' production tag keeps it all, for the developer tools.
 */
export function leaveBrowserOut(): () => void {
  const off = new AbortController()
  const refuse = <K extends keyof WindowEventMap>(type: K, when: (e: WindowEventMap[K]) => boolean = () => true) =>
    window.addEventListener(type, (e) => !System.IsDebug() && when(e) && e.preventDefault(), {
      capture: true,
      passive: false,
      signal: off.signal,
    })

  refuse('contextmenu')
  refuse('keydown', isBrowserKey)
  refuse('wheel', (e) => e.ctrlKey)
  // The mouse's back and forward.
  for (const type of ['mousedown', 'mouseup'] as const) refuse(type, (e) => e.button === 3 || e.button === 4)
  refuse('dragstart')
  // Files are Wails': it refuses them outside the drop target. Anything else, such as a link,
  // would open in the window; a field takes it as text.
  for (const type of ['dragover', 'drop'] as const)
    refuse(type, (e) => !e.dataTransfer?.types.includes('Files') && !(e.target as Element).matches('input:enabled'))

  return () => off.abort()
}
