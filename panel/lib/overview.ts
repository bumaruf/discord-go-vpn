import 'server-only'

import { cache } from 'react'
import { readProvisiond } from './provisiond'

/** GET /admin/overview (testdata/contracts/admin-overview.json). */
export interface OverviewResponse {
  accounts: number
  rooms: number
  room_connections: number
  direct_paths: number
  /** RFC 3339; null while v1 connection tokens have no end date. */
  legacy_cutoff: string | null
}

/** `null` when provisiond or its database doesn't answer: the overview still shows live data. */
export const readOverview = cache(async (): Promise<OverviewResponse | null> => {
  try {
    return await readProvisiond<OverviewResponse>('/admin/overview')
  } catch (error) {
    console.error('failed to read the overview counts', error)
    return null
  }
})
