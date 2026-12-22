import { DevicesPage } from '../../peers/devices-page'

export const dynamic = 'force-dynamic'

export default function V1DevicesPage() {
  return <DevicesPage scope="invites" />
}
