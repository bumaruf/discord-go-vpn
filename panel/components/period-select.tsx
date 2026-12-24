'use client'

import { usePathname, useRouter, useSearchParams } from 'next/navigation'
import { useOptimistic, useTransition } from 'react'
import { Segmented } from '@/components/ui/segmented'
import {
  parseUsagePeriod,
  USAGE_PERIOD_LABELS,
  USAGE_PERIOD_PARAM,
  USAGE_PERIODS,
  withUsagePeriod,
  type UsagePeriod,
} from '@/lib/usage-period'

export function useUsagePeriod(): UsagePeriod {
  return parseUsagePeriod(useSearchParams().get(USAGE_PERIOD_PARAM))
}

/**
 * `refetch` is for a page whose server component reads the period. Without it only the query
 * string changes, and the client components reading it follow.
 */
export function PeriodSelect({
  refetch = false,
  disabled = false,
}: {
  refetch?: boolean
  disabled?: boolean
}) {
  const pathname = usePathname()
  const params = useSearchParams()
  const router = useRouter()
  const [pending, startTransition] = useTransition()
  const [period, showPeriod] = useOptimistic(parseUsagePeriod(params.get(USAGE_PERIOD_PARAM)))

  function select(next: UsagePeriod) {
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
    <div aria-busy={pending} className="transition-opacity aria-busy:opacity-70 max-sm:w-full">
      <Segmented
        label="Período do consumo"
        value={period}
        options={USAGE_PERIODS.map((value) => ({ value, label: USAGE_PERIOD_LABELS[value] }))}
        onChange={select}
        stretch
        disabled={disabled}
      />
    </div>
  )
}
