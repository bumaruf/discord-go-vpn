'use client'

import { useRouter } from 'next/navigation'
import { useOptimistic, useTransition } from 'react'
import { Segmented } from '@/components/ui/segmented'
import { AUDIT_KINDS, auditHref, type AuditKind } from './audit-log'

const LABELS: Record<AuditKind, string> = {
  all: 'Tudo',
  accounts: 'Contas',
  devices: 'Dispositivos',
  invites: 'Convites',
  rooms: 'Salas',
  settings: 'Configurações',
}

const OPTIONS = AUDIT_KINDS.map((value) => ({ value, label: LABELS[value] }))

/** Goes back to the newest actions, since the page's cursor belongs to the previous filter. */
export function AuditFilter({ kind }: { kind: AuditKind }) {
  const router = useRouter()
  const [, startTransition] = useTransition()
  const [shown, show] = useOptimistic(kind)

  return (
    <Segmented
      label="Filtrar por tipo de ação"
      value={shown}
      options={OPTIONS}
      onChange={(next) =>
        startTransition(() => {
          show(next)
          router.replace(auditHref(next), { scroll: false })
        })
      }
    />
  )
}
