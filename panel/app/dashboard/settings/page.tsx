import { CircleAlert } from 'lucide-react'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { PageHeader } from '@/components/ui/page-header'
import { requireAdminPage } from '@/lib/require-admin'
import { readSettings, type ServerSettings } from '@/lib/settings'
import { ROUTES } from '../routes'
import { SettingsForm } from './settings-form'

export const dynamic = 'force-dynamic'

export default async function SettingsPage() {
  await requireAdminPage()
  const settings = await load()
  return (
    <>
      <PageHeader
        title={ROUTES.settings.title}
        description="Limites do servidor. Mudam sem reiniciar nada."
      />
      {settings ? (
        <SettingsForm settings={settings} />
      ) : (
        <Alert variant="destructive">
          <CircleAlert />
          <AlertTitle>O servidor não respondeu</AlertTitle>
          <AlertDescription>
            Enquanto isso ele segue com as últimas configurações que leu. Recarregue para tentar de
            novo.
          </AlertDescription>
        </Alert>
      )}
    </>
  )
}

async function load(): Promise<ServerSettings | null> {
  try {
    return await readSettings()
  } catch (error) {
    console.error('failed to read the settings', error)
    return null
  }
}
