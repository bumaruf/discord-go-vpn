import { Notice } from '@/components/ui/notice'
import { PageHeader } from '@/components/ui/page-header'
import { monthlyQuotaGb } from '@/lib/env'
import { requireAdminPage } from '@/lib/require-admin'
import { readSettings } from '@/lib/settings'
import type { ServerSettings } from '@/lib/settings-limits'
import { ROUTES } from '../routes'
import { FixedLimits } from './fixed-limits'
import { SettingsForm } from './settings-form'

export const dynamic = 'force-dynamic'

export default async function SettingsPage() {
  await requireAdminPage()
  const settings = await load()
  return (
    <div className="mx-auto flex w-full max-w-[760px] flex-col gap-6">
      <PageHeader
        title={ROUTES.settings.title}
        description="Limites do servidor. Mudam sem reiniciar nada."
      />
      {settings ? (
        <SettingsForm settings={settings} />
      ) : (
        <Notice tone="error" title="O servidor não respondeu">
          Enquanto isso ele segue com as últimas configurações que leu. Recarregue para tentar de
          novo.
        </Notice>
      )}
      <FixedLimits quotaGb={monthlyQuotaGb()} />
    </div>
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
