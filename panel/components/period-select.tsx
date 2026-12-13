'use client'

import { usePathname, useRouter, useSearchParams } from 'next/navigation'
import { useOptimistic, useTransition } from 'react'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import {
  parseUsagePeriod,
  USAGE_PERIOD_LABELS,
  USAGE_PERIOD_PARAM,
  USAGE_PERIODS,
  withUsagePeriod,
  type UsagePeriod,
} from '@/lib/usage-period'
import { cn } from '@/lib/utils'

export function useUsagePeriod(): UsagePeriod {
  return parseUsagePeriod(useSearchParams().get(USAGE_PERIOD_PARAM))
}

/**
 * `refetch` is for a page whose server component reads the period. Without it only the query
 * string changes, and the client components reading it follow.
 */
export function PeriodSelect({ refetch = false }: { refetch?: boolean }) {
  const pathname = usePathname()
  const params = useSearchParams()
  const router = useRouter()
  const [pending, startTransition] = useTransition()
  const [period, showPeriod] = useOptimistic(parseUsagePeriod(params.get(USAGE_PERIOD_PARAM)))

  function select(value: string) {
    const next = value as UsagePeriod
    const query = withUsagePeriod(params, next)
    const url = query.size > 0 ? `${pathname}?${query}` : pathname

    if (!refetch) {
      window.history.replaceState(null, '', url)
      return
    }
    startTransition(() => {
      showPeriod(next)
      router.replace(url, { scroll: false })
    })
  }

  return (
    <Tabs value={period} onValueChange={select} aria-busy={pending}>
      <TabsList aria-label="Período do consumo" className={cn(pending && 'opacity-70')}>
        {USAGE_PERIODS.map((option) => (
          <TabsTrigger key={option} value={option} className="px-2.5">
            {USAGE_PERIOD_LABELS[option]}
          </TabsTrigger>
        ))}
      </TabsList>
    </Tabs>
  )
}
