'use client'

import { ChevronRight, KeyRound, Monitor, Search, X } from 'lucide-react'
import Link from 'next/link'
import { useRouter } from 'next/navigation'
import { useEffect, useId, useRef, useState } from 'react'
import { useLiveState } from '@/components/live-provider'
import { Avatar } from '@/components/ui/avatar'
import { Button } from '@/components/ui/button'
import { DialogClose, DialogContent, DialogTitle } from '@/components/ui/dialog'
import { Notice } from '@/components/ui/notice'
import { search, type SearchGroup, type SearchIndex, type SearchResult } from './search-index'

export type SearchStatus = 'loading' | 'ready' | 'database-down' | 'failed'

interface SearchDialogProps {
  index: SearchIndex | null
  status: SearchStatus
  onRetry: () => void
  onClose: () => void
  onCloseAutoFocus: (event: Event) => void
}

export function SearchDialog({ onCloseAutoFocus, ...props }: SearchDialogProps) {
  return (
    <DialogContent
      showCloseButton={false}
      aria-describedby={undefined}
      onCloseAutoFocus={onCloseAutoFocus}
      className="top-16 flex max-h-[calc(100dvh-5rem)] translate-y-0 flex-col gap-0 p-2 max-sm:top-3 max-sm:max-h-[calc(100dvh-1.5rem)] max-sm:max-w-[calc(100%-1.5rem)] sm:max-w-[600px]"
    >
      <DialogTitle className="sr-only">Buscar</DialogTitle>
      <SearchBody {...props} />
    </DialogContent>
  )
}

/** Mounted with the dialog, so each opening starts with an empty query. */
function SearchBody({
  index,
  status,
  onRetry,
  onClose,
}: Omit<SearchDialogProps, 'onCloseAutoFocus'>) {
  const router = useRouter()
  const { snapshot } = useLiveState()
  const [query, setQuery] = useState('')
  const [activeId, setActiveId] = useState<string | null>(null)
  const [openedAt] = useState(Date.now)
  const listId = useId()
  const optionId = (result: SearchResult) => `${listId}-${result.id}`

  const groups = index ? search(index, snapshot.peers, query, openedAt) : []
  const results = groups.flatMap((group) => group.results)
  // By id, not position: the live peers can add a result above the chosen one.
  const activeIndex = Math.max(
    0,
    results.findIndex((result) => result.id === activeId),
  )
  const active = results.at(activeIndex)

  function onKeyDown(event: React.KeyboardEvent) {
    if (event.nativeEvent.isComposing || !active) return
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault()
      const step = event.key === 'ArrowDown' ? 1 : -1
      setActiveId(results[(activeIndex + step + results.length) % results.length].id)
    } else if (event.key === 'Enter') {
      event.preventDefault()
      onClose()
      router.push(active.href)
    }
  }

  return (
    <>
      <div className="flex items-center gap-2 border-b pr-1 pb-2 pl-3">
        <Search className="size-4 shrink-0 text-muted-foreground" aria-hidden />
        <input
          type="text"
          role="combobox"
          aria-label="Buscar"
          aria-autocomplete="list"
          aria-expanded={results.length > 0}
          aria-controls={results.length > 0 ? listId : undefined}
          aria-activedescendant={active && optionId(active)}
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
          enterKeyHint="go"
          placeholder="Conta, e-mail, dispositivo, IP ou chave"
          value={query}
          onChange={(event) => {
            setQuery(event.target.value)
            setActiveId(null)
          }}
          onKeyDown={onKeyDown}
          className="h-11 min-w-0 flex-1 bg-transparent text-base outline-none placeholder:text-faint sm:text-[15px]"
        />
        <DialogClose asChild>
          <Button variant="ghost" size="icon" aria-label="Fechar">
            <X />
          </Button>
        </DialogClose>
      </div>

      <div className="min-h-0 overflow-y-auto">
        <LoadProblem status={status} onRetry={onRetry} />
        {results.length > 0 ? (
          <div role="listbox" id={listId} aria-label="Resultados">
            {groups.map((group) => (
              <ResultGroup key={group.title} group={group}>
                {group.results.map((result) => (
                  <ResultOption
                    key={result.id}
                    id={optionId(result)}
                    result={result}
                    active={result === active}
                    onPoint={() => setActiveId(result.id)}
                    onOpen={onClose}
                  />
                ))}
              </ResultGroup>
            ))}
          </div>
        ) : null}
        <SearchMessage
          query={query.trim()}
          found={results.length}
          status={status}
          loaded={index !== null}
        />
      </div>
    </>
  )
}

function LoadProblem({ status, onRetry }: { status: SearchStatus; onRetry: () => void }) {
  if (status !== 'database-down' && status !== 'failed') return null
  return (
    <div className="pt-2">
      <Notice
        tone="error"
        title={status === 'failed' ? 'Não consegui carregar a busca' : 'O banco não respondeu'}
        action={
          <Button variant="outline" onClick={onRetry}>
            Tentar de novo
          </Button>
        }
      >
        {status === 'failed' ? 'Se continuar, recarregue a página.' : null}
      </Notice>
    </div>
  )
}

/** Always mounted, or screen readers would miss what it says first. */
function SearchMessage({
  query,
  found,
  status,
  loaded,
}: {
  query: string
  found: number
  status: SearchStatus
  loaded: boolean
}) {
  let message = ''
  if (!loaded) message = status === 'loading' && query ? 'Carregando…' : ''
  else if (query && found === 0) message = `Nada encontrado para “${query}”.`

  return (
    <div role="status">
      {message ? (
        <p className="px-3 py-6 text-center text-[13px] wrap-anywhere text-muted-foreground">
          {message}
        </p>
      ) : null}
      {found > 0 ? (
        <span className="sr-only">{found === 1 ? '1 resultado' : `${found} resultados`}</span>
      ) : null}
    </div>
  )
}

function ResultGroup({ group, children }: { group: SearchGroup; children: React.ReactNode }) {
  const titleId = useId()
  return (
    <div role="group" aria-labelledby={titleId}>
      <div
        id={titleId}
        className="flex justify-between gap-3 px-2.5 pt-2.5 pb-1 text-xs font-medium text-muted-foreground"
      >
        {group.title}
        {group.more > 0 ? (
          <span className="font-normal text-faint">
            {group.more === 1 ? 'e mais 1' : `e mais ${group.more}`}
          </span>
        ) : null}
      </div>
      {children}
    </div>
  )
}

function ResultOption({
  id,
  result,
  active,
  onPoint,
  onOpen,
}: {
  id: string
  result: SearchResult
  active: boolean
  onPoint: () => void
  onOpen: () => void
}) {
  const ref = useRef<HTMLAnchorElement>(null)
  useEffect(() => {
    if (active) ref.current?.scrollIntoView({ block: 'nearest' })
  }, [active])

  return (
    <Link
      ref={ref}
      id={id}
      role="option"
      aria-selected={active}
      // The focus stays on the field, which points here with aria-activedescendant.
      tabIndex={-1}
      prefetch={false}
      href={result.href}
      onPointerMove={active ? undefined : onPoint}
      onNavigate={onOpen}
      className="flex min-h-12 items-center gap-2.5 rounded-lg px-2.5 py-1.5 outline-none aria-selected:bg-muted"
    >
      <ResultIcon result={result} />
      <span className="flex min-w-0 flex-1 flex-col">
        <span className="truncate text-sm font-medium">{result.title}</span>
        <span className="truncate text-xs text-muted-foreground">{result.detail}</span>
      </span>
      <ChevronRight className="size-3.5 shrink-0 text-faint" aria-hidden />
    </Link>
  )
}

function ResultIcon({ result }: { result: SearchResult }) {
  if (result.kind === 'account') return <Avatar name={result.title} tone={result.tone} />
  const Icon = result.kind === 'device' ? Monitor : KeyRound
  return <Icon className="size-[18px] shrink-0 text-muted-foreground" aria-hidden />
}
