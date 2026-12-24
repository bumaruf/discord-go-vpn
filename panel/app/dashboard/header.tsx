'use client'

import Link from 'next/link'
import { useLiveState } from '@/components/live-provider'
import { BrandMark } from '@/components/ui/brand-mark'
import { StatusDot, type StatusTone } from '@/components/ui/status-dot'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { formatSince } from '@/lib/format'
import type { LiveSource } from '@/lib/live-snapshot'
import { AccountMenu, type SignedInAdmin } from './account-menu'
import { Navigation } from './navigation'
import { ROUTES } from './routes'
import { PanelSearch } from './search/panel-search'

const SOURCE_STATUS: Record<LiveSource, { text: string; tone: StatusTone }> = {
  live: { text: 'Ao vivo', tone: 'online' },
  offline: { text: 'Sem conexão ao vivo', tone: 'blocked' },
  connecting: { text: 'Conectando', tone: 'offline' },
}

export function Header({ admin }: { admin: SignedInAdmin }) {
  return (
    <header className="sticky top-0 z-40 flex min-h-14 flex-wrap items-center gap-x-4 gap-y-1.5 border-b border-hairline bg-background px-4 py-2 sm:px-6 max-sm:gap-x-2">
      <Link
        href={ROUTES.overview.href}
        className="flex items-center gap-2.5 rounded-lg text-sm font-semibold tracking-tight max-sm:text-[15px]"
      >
        <BrandMark className="size-6 [&_svg]:size-3.5" />
        Shade
        <span className="font-normal text-faint">Painel</span>
      </Link>
      <Navigation />
      <PanelSearch />
      <LiveStatus />
      <AccountMenu admin={admin} />
    </header>
  )
}

/** Not on a phone, where the overview's headline already says it. */
function LiveStatus() {
  const { source, snapshot } = useLiveState()
  const status = SOURCE_STATUS[source]

  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span
          tabIndex={0}
          className="flex items-center gap-2 rounded text-xs text-muted-foreground max-sm:hidden"
        >
          <StatusDot tone={status.tone} pulse={source === 'live'} />
          {status.text}
        </span>
      </TooltipTrigger>
      <TooltipContent>
        {snapshot.generated_at
          ? `Atualizado ${formatSince(snapshot.generated_at)}`
          : 'Nenhuma atualização recebida'}
      </TooltipContent>
    </Tooltip>
  )
}
