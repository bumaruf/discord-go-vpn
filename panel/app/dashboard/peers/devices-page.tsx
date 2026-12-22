import { Suspense } from 'react'
import { readDevices } from '@/lib/devices'
import { DeviceList } from './device-list'
import type { DeviceScope } from './device-scope'

export async function DevicesPage({ scope }: { scope: DeviceScope }) {
  const directory = await readDevices()

  // Without a Suspense boundary, useSearchParams makes the whole page render only in the browser.
  return (
    <Suspense fallback={null}>
      <DeviceList
        scope={scope}
        devices={directory?.devices ?? null}
        labels={directory?.labels ?? null}
      />
    </Suspense>
  )
}
