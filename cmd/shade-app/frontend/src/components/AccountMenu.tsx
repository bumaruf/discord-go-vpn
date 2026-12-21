import { LogOut, Settings2, Smartphone } from 'lucide-react'
import { useEffect, useRef, useState, type KeyboardEvent } from 'react'
import { api, type State } from '../api'
import type { Screen } from '../App'
import { cn } from './cn'
import { LoginQRDialog } from './LoginQRDialog'
import { segmentForKey } from './segments'

const items = [
  { value: 'phone', label: 'Entrar no celular', Icon: Smartphone },
  { value: 'settings', label: 'Configurações', Icon: Settings2 },
  { value: 'logout', label: 'Sair da conta', Icon: LogOut },
] as const

type Item = (typeof items)[number]['value']

const [first] = items
const last = items[items.length - 1]

/** The avatar in the app's bar, and the menu it opens. */
export function AccountMenu({ state, go }: { state: State; go: (s: Screen) => void }) {
  const { nickname, email } = state.account
  // The item the open menu starts on, or null while it is closed.
  const [start, setStart] = useState<Item | null>(null)
  const [phoneLogin, setPhoneLogin] = useState(false)
  const root = useRef<HTMLDivElement>(null)
  const button = useRef<HTMLButtonElement>(null)
  const open = start !== null

  useEffect(() => {
    if (!open) return
    const outside = (e: Event) => !root.current?.contains(e.target as Node) && setStart(null)
    document.addEventListener('mousedown', outside)
    document.addEventListener('focusin', outside)
    return () => {
      document.removeEventListener('mousedown', outside)
      document.removeEventListener('focusin', outside)
    }
  }, [open])

  function close() {
    button.current?.focus()
    setStart(null)
  }

  function choose(item: Item) {
    close()
    if (item === 'phone') setPhoneLogin(true)
    if (item === 'settings') go({ name: 'settings' })
    if (item === 'logout') api.logout()
  }

  function onButtonKey(e: KeyboardEvent) {
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
    e.preventDefault()
    setStart((e.key === 'ArrowDown' ? first : last).value)
  }

  function onItemKey(e: KeyboardEvent<HTMLElement>, item: Item) {
    if (e.key === 'Escape') {
      e.preventDefault()
      close()
    }
    // With the focus back on the button, the browser's own Tab goes on from there.
    if (e.key === 'Tab') close()
    const next = segmentForKey<Item>([...items], item, e.key)
    if (!next) return
    e.preventDefault()
    e.currentTarget.parentElement?.querySelector<HTMLElement>(`[data-item=${next}]`)?.focus()
  }

  return (
    <div ref={root} className="relative ml-auto">
      <button
        ref={button}
        type="button"
        aria-label={`Conta de ${nickname}: celular, configurações e sair`}
        aria-haspopup="menu"
        aria-expanded={open}
        onClick={() => setStart(open ? null : first.value)}
        onKeyDown={onButtonKey}
        className={cn('flex size-10 items-center justify-center rounded-full press hover:bg-surface-hover', open && 'bg-surface-hover')}
      >
        <span
          aria-hidden
          className="flex size-7 items-center justify-center rounded-full bg-foreground text-xs font-semibold text-black"
        >
          {(nickname.trim()[0] ?? '?').toUpperCase()}
        </span>
      </button>

      {open && (
        <div
          // Or pressing the name would take the focus, and the keyboard with it, from the items.
          onMouseDown={(e) => e.preventDefault()}
          className="absolute top-full right-0 mt-1 flex w-[248px] origin-top-right animate-pop flex-col rounded-[14px] border border-border bg-surface-overlay p-1.5 shadow-menu"
        >
          <div className="mb-1.5 flex flex-col border-b border-muted px-2.5 pt-2 pb-2.5">
            <span className="truncate font-medium">{nickname}</span>
            <span className="truncate text-xs text-muted-foreground">{email}</span>
          </div>
          <div role="menu" aria-label="Conta" className="flex flex-col gap-0.5">
            {items.map(({ value, label, Icon }) => (
              <button
                key={value}
                type="button"
                role="menuitem"
                data-item={value}
                tabIndex={-1}
                autoFocus={value === start}
                onClick={() => choose(value)}
                onKeyDown={(e) => onItemKey(e, value)}
                // One lit item, whether the mouse or the arrows lead.
                onMouseMove={(e) => e.currentTarget.focus()}
                className={cn(
                  'flex h-10 items-center gap-2.5 rounded-[9px] px-2.5 text-left press focus-visible:-outline-offset-2! [&_svg]:size-4',
                  value === 'logout'
                    ? // The line above it, in the middle of the gap it opens.
                      'relative mt-[11px] text-danger before:absolute before:inset-x-0 before:-top-[7px] before:h-px before:bg-muted focus:bg-destructive/12'
                    : 'focus:bg-surface-hover [&_svg]:text-muted-foreground',
                )}
              >
                <Icon aria-hidden />
                {label}
              </button>
            ))}
          </div>
        </div>
      )}

      {phoneLogin && (
        <LoginQRDialog
          server={state.server}
          onClose={() => {
            setPhoneLogin(false)
            button.current?.focus()
          }}
        />
      )}
    </div>
  )
}
