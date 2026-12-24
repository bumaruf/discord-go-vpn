'use client'

import Link from 'next/link'
import { usePathname } from 'next/navigation'
import { useLiveState } from '@/components/live-provider'
import { isRouteActive, PANEL_TABS, ROUTES } from './routes'

export function Navigation() {
  const { snapshot } = useLiveState()
  const pathname = usePathname()

  return (
    <nav
      aria-label="Seções do painel"
      className="flex gap-0.5 overflow-x-auto rounded-lg border bg-card p-[3px] max-lg:order-last max-lg:w-full"
    >
      {PANEL_TABS.map((route) => (
        <Link
          key={route.href}
          href={route.href}
          aria-current={isRouteActive(route.href, pathname) ? 'page' : undefined}
          className="flex h-[30px] items-center gap-2 rounded-md px-3 text-[13px] font-medium whitespace-nowrap text-muted-foreground transition-colors outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring aria-[current=page]:bg-border aria-[current=page]:text-foreground max-lg:h-[38px] max-lg:flex-[1_0_auto] max-lg:justify-center"
        >
          {route.title}
          {route === ROUTES.accounts && snapshot.online > 0 ? (
            <span
              title="Dispositivos no túnel do Discord agora"
              className="inline-flex h-[18px] min-w-[18px] items-center justify-center rounded-full bg-success/16 px-1.5 text-[11px] font-semibold text-success tabular-nums"
            >
              {snapshot.online}
            </span>
          ) : null}
        </Link>
      ))}
    </nav>
  )
}
