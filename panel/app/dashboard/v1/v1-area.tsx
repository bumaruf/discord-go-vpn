'use client'

import { CircleCheck } from 'lucide-react'
import { usePathname } from 'next/navigation'
import { useLiveState } from '@/components/live-provider'
import { Card } from '@/components/ui/card'
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@/components/ui/empty'
import { StatusDot } from '@/components/ui/status-dot'
import { NavTab } from '../nav-tab'
import { INACTIVE_AFTER_DAYS } from '../peers/device-filters'
import { useRegistry } from '../registry-provider'
import { V1_ROUTES } from '../routes'
import type { CutoffView } from './cutoff'
import { v1Usage, type V1Usage } from './v1-usage'

/** The cutoff, how many devices still use v1 and the two tabs, over the page of the tab. */
export function V1Area({ cutoff, children }: { cutoff: CutoffView; children: React.ReactNode }) {
  const registry = useRegistry()
  const { snapshot } = useLiveState()
  const pathname = usePathname()
  const usage = v1Usage(registry, snapshot.peers)

  if (!usage.exists) {
    return (
      <Card>
        <Empty className="py-16">
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <CircleCheck />
            </EmptyMedia>
            <EmptyTitle>Ninguém mais usa a versão 1</EmptyTitle>
            <EmptyDescription>
              Não sobrou nenhum token nem dispositivo. Quem é novo entra por um link de convite, em
              Convites.
            </EmptyDescription>
          </EmptyHeader>
        </Empty>
      </Card>
    )
  }

  return (
    <>
      <Summary cutoff={cutoff} usage={usage} complete={registry.devices !== null} />
      <div className="flex flex-col gap-6">
        <nav className="flex border-b *:first:-ml-2" aria-label="Seções da versão 1">
          {Object.values(V1_ROUTES).map((route) => (
            <NavTab
              key={route.href}
              href={route.href}
              active={pathname === route.href}
              className="-mb-px"
            >
              {route.title}
            </NavTab>
          ))}
        </nav>
        {children}
      </div>
    </>
  )
}

function Summary({
  cutoff,
  usage,
  complete,
}: {
  cutoff: CutoffView
  usage: V1Usage
  complete: boolean
}) {
  return (
    <Card className="py-0">
      <dl className="grid divide-y sm:grid-cols-[2fr_1fr] sm:divide-x sm:divide-y-0">
        <div className="flex flex-col gap-2 p-4 sm:p-6">
          <dt className="text-sm text-muted-foreground">{cutoff.label}</dt>
          <dd className="flex flex-col gap-2">
            <span className="text-3xl font-semibold tracking-tight text-balance sm:text-4xl">
              {cutoff.headline}
            </span>
            <span className="text-sm text-muted-foreground">{cutoff.note}</span>
          </dd>
        </div>
        <div className="flex flex-col gap-2 p-4 sm:p-6">
          <dt className="text-sm text-muted-foreground">
            {!complete
              ? 'Dispositivos conectados'
              : cutoff.working
                ? 'Dispositivos que ainda usam'
                : 'Dispositivos sem conta'}
          </dt>
          <dd className="flex flex-col gap-2">
            <span className="text-3xl font-semibold tracking-tight tabular-nums sm:text-4xl">
              {usage.inUse}
            </span>
            <span className="flex items-center gap-2 text-sm text-muted-foreground">
              {complete ? (
                <>
                  <StatusDot tone={usage.online > 0 ? 'online' : 'offline'} />
                  {inUseNote(usage)}
                </>
              ) : (
                'O banco não respondeu'
              )}
            </span>
          </dd>
        </div>
      </dl>
    </Card>
  )
}

function inUseNote({ inUse, online }: V1Usage): string {
  if (inUse === 0) return `Nenhum conectou nos últimos ${INACTIVE_AFTER_DAYS} dias`
  if (online === 0) return 'Nenhum conectado agora'
  return `${online} ${online === 1 ? 'conectado' : 'conectados'} agora`
}
