// React hears a pointer come and go through these, which a script can send as the browser does.
const send = (el: Element, type: string) => el.dispatchEvent(new MouseEvent(type, { bubbles: true }))

/** Moves the pointer over el, and takes it away. */
export const hover = (el: Element) => send(el, 'pointermove')
export const unhover = (el: Element) => send(el, 'pointerout')
