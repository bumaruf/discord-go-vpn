import 'server-only'

import { findDeviceUsage, type UsageFromDatabase } from '@/lib/usage'
import type { UsagePeriod } from '@/lib/usage-period'

/** What a Worker keeps open at once; the others would wait with their timeouts already running. */
const MAX_REQUESTS = 6

/** By device id. Never less than 30 days, which the devices table shows whatever the period. */
export async function readDevicesUsage(
  deviceIds: string[],
  period: UsagePeriod,
): Promise<Record<string, UsageFromDatabase>> {
  const usage: Record<string, UsageFromDatabase> = {}
  const waiting = [...deviceIds]

  async function readNext() {
    for (let id = waiting.shift(); id !== undefined; id = waiting.shift()) {
      usage[id] = await findDeviceUsage(id, period === 'all' ? 'all' : '30d')
    }
  }
  await Promise.all(Array.from({ length: MAX_REQUESTS }, readNext))
  return usage
}
