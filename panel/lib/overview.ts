import 'server-only'

import { readProvisiond } from './provisiond'

/** GET /admin/overview (testdata/contracts/admin-overview.json). */
export interface OverviewResponse {
  accounts: number
  rooms: number
  room_connections: number
  direct_paths: number
}

/** `null` when provisiond or its database doesn't answer: the overview still shows live data. */
export async function readOverview(): Promise<OverviewResponse | null> {
  try {
    return await readProvisiond<OverviewResponse>('/admin/overview')
  } catch (error) {
    console.error('failed to read the overview counts', error)
    return null
  }
}
