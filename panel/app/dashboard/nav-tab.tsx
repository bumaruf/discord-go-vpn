import Link from 'next/link'
import { useSearchParams } from 'next/navigation'
import type { ReactNode } from 'react'
import { USAGE_PERIOD_PARAM } from '@/lib/usage-period'
import { cn } from '@/lib/utils'

/** A link of a row of page tabs, underlined on the page it opens. */
export function NavTab({
  href,
  active,
  className,
  children,
}: {
  href: string
  active: boolean
  className?: string
  children: ReactNode
}) {
  // The picked period follows the admin from page to page.
  const period = useSearchParams().get(USAGE_PERIOD_PARAM)
  const query = period ? `?${new URLSearchParams({ [USAGE_PERIOD_PARAM]: period })}` : ''

  return (
    <Link
      href={`${href}${query}`}
      aria-current={active ? 'page' : undefined}
      className={cn(
        'group relative flex h-11 shrink-0 items-center px-1 text-sm text-muted-foreground transition-colors hover:text-foreground',
        'after:absolute after:inset-x-2 after:bottom-0 after:h-0.5 after:rounded-full after:bg-foreground after:opacity-0',
        active && 'text-foreground after:opacity-100',
        className,
      )}
    >
      <span className="flex items-center gap-2 rounded-md px-2 py-1.5 group-hover:bg-accent">
        {children}
      </span>
    </Link>
  )
}
