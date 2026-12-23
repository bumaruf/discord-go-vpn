import { Suspense } from 'react'
import { readDevices } from '@/lib/devices'
import { requireAdminPage } from '@/lib/require-admin'
import { DeviceList } from './device-list'

export const dynamic = 'force-dynamic'

export default async function PeersPage() {
  await requireAdminPage()
  const directory = await readDevices()

  // Without a Suspense boundary, useSearchParams makes the whole page render only in the browser.
  return (
    <Suspense fallback={null}>
      <DeviceList devices={directory?.devices ?? null} labels={directory?.labels ?? null} />
    </Suspense>
  )
}
