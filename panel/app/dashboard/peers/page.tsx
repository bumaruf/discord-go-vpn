import { DevicesPage } from './devices-page'

export const dynamic = 'force-dynamic'

export default function PeersPage() {
  return <DevicesPage scope="accounts" />
}
