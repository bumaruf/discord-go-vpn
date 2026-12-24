import { redirect } from 'next/navigation'
import { readDevices } from '@/lib/devices'
import { requireAdminPage } from '@/lib/require-admin'
import { accountHref, DEVICE_PARAM, ROUTES } from '../routes'

/** The devices moved into their accounts; the old list's links still open what they pointed to. */
export default async function PeersPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>
}) {
  await requireAdminPage()
  const deviceId = (await searchParams)[DEVICE_PARAM]
  const devices = deviceId ? await readDevices() : null
  const device = devices?.find(({ id }) => id === deviceId)
  redirect(device ? accountHref(device.accountId, device.id) : ROUTES.accounts.href)
}
