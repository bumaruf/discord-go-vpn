import { Fragment, useId, useLayoutEffect, useRef, useState, type ClipboardEvent, type KeyboardEvent, type MouseEvent, type Ref } from 'react'
import { erase, nextBox, put, type Slots } from '../codeInput'
import { cn } from './cn'

/**
 * A code typed a character per box. One input lies over the boxes, so it is one field to a screen
 * reader and to the clipboard. value may have spaces where a box was emptied (isWhole).
 */
export function CodeInput({
  ref,
  label,
  length,
  splitAt,
  value,
  accept,
  onChange,
  onText,
  invalid = false,
  readOnly = false,
  describedBy,
  numeric = false,
}: {
  ref?: Ref<HTMLInputElement>
  label: string
  length: number
  /** Where the dash goes. */
  splitAt?: number
  value: Slots
  /** The character a typed one stands for, or empty for one the code never has. */
  accept: (char: string) => string
  onChange: (value: Slots) => void
  /** Text that came at once, pasted or filled in. */
  onText: (text: string) => void
  invalid?: boolean
  readOnly?: boolean
  describedBy?: string
  /** Six digits from an email, which the system may offer to fill in. */
  numeric?: boolean
}) {
  const id = useId()
  const field = useRef<HTMLInputElement>(null)
  const boxes = useRef<(HTMLSpanElement | null)[]>([])
  const [focused, setFocused] = useState(false)
  const [at, setAt] = useState(() => nextBox(value, length))
  const [own, setOwn] = useState(value)
  // Changed from outside, as by a pasted link.
  if (value !== own) {
    setOwn(value)
    setAt(nextBox(value, length))
  }

  // Where a screen reader reads, and what it says when an arrow moves.
  useLayoutEffect(() => {
    if (focused) field.current?.setSelectionRange(at, at + 1)
  }, [at, value, focused])

  function change(slots: Slots, next: number) {
    setOwn(slots)
    setAt(Math.min(next, length - 1))
    onChange(slots)
  }

  function onKeyDown(e: KeyboardEvent<HTMLInputElement>) {
    if (e.ctrlKey || e.metaKey || e.altKey) {
      // What erases a word in a text erases the code here.
      if (e.key !== 'Backspace' && e.key !== 'Delete') return
      e.preventDefault()
      if (!readOnly) change('', 0)
      return
    }
    const reach = Math.min(value.length, length - 1)
    const move = { ArrowLeft: at - 1, ArrowRight: at + 1, Home: 0, End: reach }[e.key]
    if (move !== undefined) {
      e.preventDefault()
      setAt(Math.max(0, Math.min(move, reach)))
      return
    }
    if (readOnly) return
    const { selectionStart, selectionEnd } = e.currentTarget
    const all = value.length > 1 && selectionStart === 0 && selectionEnd === value.length
    if (e.key === 'Backspace' || e.key === 'Delete') {
      e.preventDefault()
      if (all) change('', 0)
      else if (e.key === 'Delete') change(put(value, at, ' ').trimEnd(), at)
      else {
        const erased = erase(value, at)
        change(erased.slots, erased.at)
      }
    } else if (e.key.length === 1) {
      e.preventDefault()
      const char = accept(e.key)
      if (char) change(all ? char : put(value, at, char), all ? 1 : at + 1)
    }
  }

  function onPaste(e: ClipboardEvent) {
    e.preventDefault()
    if (!readOnly) onText(e.clipboardData.getData('text'))
  }

  function onCopy(e: ClipboardEvent) {
    e.preventDefault()
    const dash = splitAt !== undefined && value.length > splitAt
    e.clipboardData.setData('text/plain', dash ? `${value.slice(0, splitAt)}-${value.slice(splitAt)}` : value)
  }

  function onCut(e: ClipboardEvent) {
    onCopy(e)
    if (!readOnly) change('', 0)
  }

  function onMouseDown(e: MouseEvent) {
    if (e.button !== 0) return
    e.preventDefault()
    field.current?.focus()
    const box = boxes.current.findIndex((el) => el && e.clientX <= el.getBoundingClientRect().right)
    setAt(Math.min(box < 0 ? length - 1 : box, value.length))
  }

  return (
    <div className="relative flex w-fit items-center gap-2">
      <label htmlFor={id} className="sr-only">
        {label}
      </label>
      {Array.from({ length }, (_, i) => (
        <Fragment key={i}>
          {i === splitAt && <span aria-hidden className="h-0.5 w-3 rounded-full bg-line-hover" />}
          <span
            ref={(el) => {
              boxes.current[i] = el
            }}
            aria-hidden
            data-current={(focused && i === at) || undefined}
            className={cn(
              'flex h-14 w-12 items-center justify-center rounded-xl border bg-black font-mono text-2xl font-medium transition-colors',
              invalid ? 'border-danger-field' : 'border-line-control',
              focused && i === at && 'border-ring outline-2 outline-ring/40',
            )}
          >
            {value[i]?.trim() || (focused && i === at && !readOnly && <span className="h-6 w-px animate-caret bg-foreground" />)}
          </span>
        </Fragment>
      ))}
      <input
        ref={(el) => {
          field.current = el
          if (typeof ref === 'function') ref(el)
          else if (ref) ref.current = el
        }}
        id={id}
        type="text"
        autoFocus
        inputMode={numeric ? 'numeric' : 'text'}
        autoComplete={numeric ? 'one-time-code' : 'off'}
        autoCapitalize="characters"
        spellCheck={false}
        value={value}
        readOnly={readOnly}
        aria-invalid={invalid}
        aria-describedby={describedBy}
        onChange={(e) => onText(e.target.value)}
        onKeyDown={onKeyDown}
        onPaste={onPaste}
        onCopy={onCopy}
        onCut={onCut}
        onMouseDown={onMouseDown}
        onFocus={() => setFocused(true)}
        onBlur={() => setFocused(false)}
        className="absolute inset-0 cursor-text bg-transparent text-transparent caret-transparent outline-none selection:bg-transparent"
      />
    </div>
  )
}
