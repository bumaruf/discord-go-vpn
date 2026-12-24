'use client'

import { useEffect } from 'react'
import { Button } from '@/components/ui/button'
import { Notice } from '@/components/ui/notice'

export default function DashboardError({ error, retry }: { error: Error; retry: () => void }) {
  useEffect(() => console.error(error), [error])

  return (
    <Notice
      tone="error"
      title="Esta tela não abriu"
      action={<Button onClick={retry}>Tentar de novo</Button>}
    >
      Quem está conectado não é afetado.
    </Notice>
  )
}
