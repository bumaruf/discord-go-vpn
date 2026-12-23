'use client'

import { usePathname } from 'next/navigation'
import { useEffect, useRef } from 'react'
import { useLiveState } from '@/components/live-provider'
import { Badge } from '@/components/ui/badge'
import { NavTab } from './nav-tab'
import { isRouteActive, PANEL_ROUTES, ROUTES } from './routes'

export function Navigation() {
  const { snapshot } = useLiveState()
  const pathname = usePathname()

  const { online } = snapshot
  const hasOnline = online > 0

  // On a phone the row scrolls sideways, and the count that arrives with the stream can push the
  // tab of the open page out of view.
  const nav = useRef<HTMLElement>(null)
  useEffect(() => {
    nav.current
      ?.querySelector('[aria-current=page]')
      ?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  }, [pathname, hasOnline])

  return (
    <nav ref={nav} className="-mb-px flex overflow-x-auto" aria-label="Seções do painel">
      {PANEL_ROUTES.map((route) => (
        <NavTab key={route.href} href={route.href} active={isRouteActive(route.href, pathname)}>
          {route.title}
          {route === ROUTES.peers && hasOnline ? (
            <Badge variant="secondary" className="tabular-nums">
              {online}
            </Badge>
          ) : null}
        </NavTab>
      ))}
    </nav>
  )
}
