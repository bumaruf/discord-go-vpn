'use client'

import { useRouter } from 'next/navigation'
import { useTransition, type ReactNode } from 'react'
import { Button } from '@/components/ui/button'
import { Notice } from '@/components/ui/notice'

export function DatabaseDown({ children }: { children: ReactNode }) {
  const router = useRouter()
  const [pending, startTransition] = useTransition()

  return (
    <Notice
      tone="error"
      title="O banco não respondeu"
      action={
        <Button disabled={pending} onClick={() => startTransition(() => router.refresh())}>
          {pending ? 'Tentando…' : 'Tentar de novo'}
        </Button>
      }
    >
      {children}
    </Notice>
  )
}
