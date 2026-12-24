'use client'

import { Search } from 'lucide-react'
import { useEffect, useEffectEvent, useRef, useState } from 'react'
import { Dialog, DialogTrigger } from '@/components/ui/dialog'
import { SearchDialog, type SearchStatus } from './search-dialog'
import { opensSearch, type SearchIndex } from './search-index'

export function PanelSearch() {
  const [open, setOpen] = useState(false)
  const [index, setIndex] = useState<SearchIndex | null>(null)
  const [status, setStatus] = useState<SearchStatus>('loading')
  const openedFrom = useRef<HTMLElement | null>(null)

  /** At every opening, over what the last one read: what was just created is found too. */
  async function load() {
    setStatus('loading')
    try {
      const response = await fetch('/dashboard/search/data')
      if (response.ok) setIndex((await response.json()) as SearchIndex)
      setStatus(response.ok ? 'ready' : response.status === 503 ? 'database-down' : 'failed')
    } catch (error) {
      console.error('failed to load the search', error)
      setStatus('failed')
    }
  }

  function change(next: boolean) {
    setOpen(next)
    if (next) void load()
  }

  const onKeyDown = useEffectEvent((event: KeyboardEvent) => {
    if (event.defaultPrevented || !opensSearch(event)) return
    // The header can't be reached behind another dialog either.
    if (document.querySelector(':is([role=dialog], [role=alertdialog])[data-state=open]')) return
    event.preventDefault()
    openedFrom.current = document.activeElement as HTMLElement | null
    change(true)
  })

  useEffect(() => {
    const listener = (event: KeyboardEvent) => onKeyDown(event)
    window.addEventListener('keydown', listener)
    return () => window.removeEventListener('keydown', listener)
  }, [])

  /** Radix returns the focus to the button, even when a shortcut opened the dialog elsewhere. */
  function returnFocus(event: Event) {
    const from = openedFrom.current
    openedFrom.current = null
    if (!from?.isConnected || from === document.body) return
    event.preventDefault()
    from.focus()
  }

  return (
    <Dialog open={open} onOpenChange={change}>
      <DialogTrigger asChild>
        <button
          type="button"
          aria-label="Buscar conta, e-mail, dispositivo, IP ou chave"
          aria-keyshortcuts="/ Control+K Meta+K"
          className="ml-auto flex h-9 min-w-0 items-center gap-2 rounded-lg border border-input bg-background px-3 text-left text-[13px] text-faint outline-none hover:border-input-hover focus-visible:ring-2 focus-visible:ring-ring max-sm:size-11 max-sm:justify-center max-sm:border-transparent max-sm:px-0 max-sm:text-foreground sm:w-[300px]"
        >
          <Search className="size-[15px] shrink-0 max-sm:size-5" aria-hidden />
          <span className="truncate max-sm:hidden">Conta, e-mail, dispositivo ou IP</span>
        </button>
      </DialogTrigger>
      <SearchDialog
        index={index}
        status={status}
        onRetry={load}
        onClose={() => setOpen(false)}
        onCloseAutoFocus={returnFocus}
      />
    </Dialog>
  )
}
