import { ChevronDown, LogOut } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { api, type Account } from '../api'
import { Avatar, cn } from './ui'

/** The account in the header: who is signed in, and the way out. */
export function AccountMenu({ account }: { account: Account }) {
  const [open, setOpen] = useState(false)
  const root = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!open) return
    const outside = (e: Event) => !root.current?.contains(e.target as Node) && setOpen(false)
    const escape = (e: KeyboardEvent) => e.key === 'Escape' && setOpen(false)
    document.addEventListener('mousedown', outside)
    document.addEventListener('focusin', outside)
    document.addEventListener('keydown', escape)
    return () => {
      document.removeEventListener('mousedown', outside)
      document.removeEventListener('focusin', outside)
      document.removeEventListener('keydown', escape)
    }
  }, [open])

  return (
    <div ref={root} className="relative">
      <button
        type="button"
        aria-expanded={open}
        aria-controls="account-menu"
        onClick={() => setOpen(!open)}
        className={cn(
          'flex h-8 items-center gap-2 rounded-full pr-2.5 pl-1 text-sm transition-colors hover:bg-muted',
          open && 'bg-muted',
        )}
      >
        <Avatar name={account.nickname} />
        {account.nickname}
        <ChevronDown className="size-3.5 text-muted-foreground" />
      </button>
      {open && (
        <div
          id="account-menu"
          className="absolute top-full right-0 z-20 mt-1 flex w-60 flex-col rounded-lg border border-border bg-popover p-1 shadow-lg"
        >
          <div className="flex flex-col px-2 py-1.5">
            <span className="font-medium">{account.nickname}</span>
            <span className="truncate text-xs text-muted-foreground">{account.email}</span>
          </div>
          <div className="my-1 h-px bg-border" />
          <button
            type="button"
            onClick={() => api.logout()}
            className="flex h-8 items-center gap-2 rounded-md px-2 text-left text-destructive hover:bg-destructive/10 [&_svg]:size-4"
          >
            <LogOut />
            Sair da conta
          </button>
        </div>
      )}
    </div>
  )
}
