import type { Screen } from './App'

const home: Screen = { name: 'home' }

/** The screen a reopened window starts on: the one it showed before, as the Go side kept it. */
export function restoredScreen(saved: string): Screen {
  let s: unknown
  try {
    s = JSON.parse(saved)
  } catch {
    return home
  }
  if (typeof s !== 'object' || s === null) return home
  const { name, id, mode } = s as Record<string, unknown>
  switch (name) {
    case 'home':
    case 'rooms':
    case 'transfers':
    case 'settings':
      return { name }
    case 'room':
      return typeof id === 'string' ? { name, id } : home
    case 'new':
      return mode === 'create' || mode === 'join' ? { name, mode } : home
  }
  return home
}

export type Section = 'home' | 'rooms' | 'transfers'

/** The tab a screen belongs to; the settings, which open from the account menu, have none. */
export function sectionOf(screen: Screen): Section | null {
  switch (screen.name) {
    case 'settings':
      return null
    case 'home':
    case 'transfers':
      return screen.name
    default:
      return 'rooms'
  }
}
