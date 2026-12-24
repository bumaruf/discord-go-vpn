import { redirect } from 'next/navigation'
import { requireAdminPage } from '@/lib/require-admin'
import { ROUTES } from '../routes'

/** The devices moved into their accounts; bookmarks of the old list still land somewhere useful. */
export default async function PeersPage() {
  await requireAdminPage()
  redirect(ROUTES.accounts.href)
}
