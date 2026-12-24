'use client'

import { useLiveState } from '@/components/live-provider'
import { formatVolume } from '@/lib/format'
import { SettingList, SettingRow } from './setting-row'

const GB = 1024 ** 3

/** The limits only a new install of the server or the panel changes. */
export function FixedLimits({ quotaGb }: { quotaGb: number | null }) {
  const { snapshot } = useLiveState()
  const quota = quotaGb === null ? null : formatVolume(quotaGb * GB)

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
          <span className="font-mono text-[13px]">{`${quota.value} ${quota.unit}`}</span>
        ) : (
          <span className="text-[13px] text-muted-foreground">Sem cota</span>
        )}
      </SettingRow>
    </SettingList>
  )
}
