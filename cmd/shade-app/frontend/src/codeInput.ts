/** What the boxes of a code hold: a character each, or a space where one was erased. */
export type Slots = string

export const isWhole = (slots: Slots, length: number) => slots.length === length && !slots.includes(' ')

/** The box to type in next: the first empty one, or the last. */
export function nextBox(slots: Slots, length: number): number {
  const gap = slots.indexOf(' ')
  return gap >= 0 ? gap : Math.min(slots.length, length - 1)
}

/** Writes char in a box, over what was there. */
export function put(slots: Slots, at: number, char: string): Slots {
  return slots.padEnd(at).slice(0, at) + char + slots.slice(at + 1)
}

/** Backspace: empties the box or, when it already is, the one before it. */
export function erase(slots: Slots, at: number): { slots: Slots; at: number } {
  const target = (slots[at] ?? ' ') === ' ' ? Math.max(0, at - 1) : at
  return { slots: put(slots, target, ' ').trimEnd(), at: target }
}
