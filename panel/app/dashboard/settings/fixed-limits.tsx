'use client'

import { useLiveState } from '@/components/live-provider'
import { GB, volumeText } from '@/lib/format'
import { SettingList, SettingRow } from './setting-row'

/** The limits only a new install of the server or the panel changes. */
export function FixedLimits({ quotaGb }: { quotaGb: number | null }) {
  const { snapshot } = useLiveState()
  const quota = quotaGb === null ? null : volumeText(quotaGb * GB)

  return (
    <SettingList
      title="Fixos na instalação"
      aside={<span className="text-xs">Só leitura aqui</span>}
    >
      <SettingRow title="Túneis ao mesmo tempo" help="Somando todas as contas">
        <span className="font-mono text-[13px]">
          {snapshot.generated_at ? snapshot.limit : '—'}
        </span>
      </SettingRow>
      <SettingRow title="Cota de tráfego do mês" help="A barra da Visão geral">
        {quota ? (
          <span className="font-mono text-[13px]">{quota}</span>
        ) : (
          <span className="text-[13px] text-muted-foreground">Sem cota</span>
        )}
      </SettingRow>
    </SettingList>
  )
}
