'use client'

import { usePathname } from 'next/navigation'
import { Suspense, useEffect, useRef } from 'react'
import { useLiveState } from '@/components/live-provider'
import { Badge } from '@/components/ui/badge'
import { NavTab } from './nav-tab'
import { devicesInScope } from './peers/device-scope'
import { countOnline, listedDevices } from './peers/listed-devices'
import { useRegistry } from './registry-provider'
import { isRouteActive, PANEL_ROUTES, ROUTES } from './routes'
import { v1Usage, type Registry } from './v1/v1-usage'

/** Stands in until the registry arrives: only who is on the stream shows. */
const NOTHING_READ: Registry = { devices: [], invites: 0 }

export function Navigation() {
  return (
    <Suspense fallback={<NavigationTabs registry={NOTHING_READ} />}>
      <RegistryNavigation />
    </Suspense>
  )
}

function RegistryNavigation() {
  return <NavigationTabs registry={useRegistry()} />
}

function NavigationTabs({ registry }: { registry: Registry }) {
  const { snapshot } = useLiveState()
  const pathname = usePathname()

  const v1 = v1Usage(registry, snapshot)
  const v1Active = isRouteActive(ROUTES.v1.href, pathname)
  const accountsOnline = countOnline(
    devicesInScope(listedDevices(registry.devices ?? [], snapshot.peers), 'accounts'),
  )

  // On a phone the row scrolls sideways, and what arrives with the stream can push the tab of the
  // open page out of view.
  const nav = useRef<HTMLElement>(null)
  const shownTabs = [accountsOnline > 0, v1.exists, v1.online > 0].join()
  useEffect(() => {
    nav.current
      ?.querySelector('[aria-current=page]')
      ?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  }, [pathname, shownTabs])

  return (
    <nav ref={nav} className="-mb-px flex overflow-x-auto" aria-label="Seções do painel">
      {PANEL_ROUTES.map((route) => (
        <NavTab key={route.href} href={route.href} active={isRouteActive(route.href, pathname)}>
          {route.title}
          {route === ROUTES.peers && accountsOnline > 0 ? (
            <Badge variant="secondary" className="tabular-nums">
              {accountsOnline}
            </Badge>
          ) : null}
        </NavTab>
      ))}

      {v1.exists || v1Active ? (
        <div className="ml-auto flex shrink-0 items-center pl-3">
          <span className="mr-3 h-4 w-px bg-border" aria-hidden />
          <NavTab href={ROUTES.v1.href} active={v1Active} className="text-xs">
            {ROUTES.v1.title}
            {v1.online > 0 ? (
              <Badge variant="outline" className="h-4.5 px-1.5 text-inherit tabular-nums">
                {v1.online}
              </Badge>
            ) : null}
          </NavTab>
        </div>
      ) : null}
    </nav>
  )
}
