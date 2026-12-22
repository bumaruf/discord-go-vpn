import type { KeyboardEvent, ReactNode } from 'react'

export type Segment<T> = { value: T; label: ReactNode; disabled?: boolean }

/** The one option Tab stops at: the chosen one, or the first enabled when that can't be. */
export function reachableSegment<T>(options: Segment<T>[], value: T): T | undefined {
  const enabled = options.filter((o) => !o.disabled)
  return (enabled.find((o) => o.value === value) ?? enabled[0])?.value
}

/** The option a key moves to from the one Tab stops at; undefined for any other key. */
export function segmentForKey<T>(options: Segment<T>[], value: T, key: string): T | undefined {
  const enabled = options.filter((o) => !o.disabled)
  if (key === 'Home') return enabled[0]?.value
  if (key === 'End') return enabled.at(-1)?.value
  const step = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[key]
  if (!step || enabled.length === 0) return undefined
  const from = enabled.findIndex((o) => o.value === reachableSegment(options, value))
  return enabled[(from + step + enabled.length) % enabled.length].value
}

/** Handles the arrows of a row of buttons, one per option and in their order: chooses and focuses. */
export function onSegmentKey<T>(options: Segment<T>[], value: T, onChange: (value: T) => void) {
  return (e: KeyboardEvent<HTMLElement>) => {
    const next = segmentForKey(options, value, e.key)
    if (next === undefined) return
    e.preventDefault()
    const at = options.findIndex((o) => o.value === next)
    ;(e.currentTarget.children[at] as HTMLElement).focus()
    if (next !== value) onChange(next)
  }
}

/** The look of a row of options, which the tabs of the app's bar share: the track, and an option on it. */
export const segmentTrack = 'flex gap-0.5 rounded-[11px] border border-line-segment bg-surface-inset p-[3px]'
export const segmentTab = (chosen: boolean) =>
  chosen
    ? 'bg-muted text-foreground shadow-tab'
    : 'text-muted-foreground hover:text-foreground'
