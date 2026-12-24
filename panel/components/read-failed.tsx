'use client'

import { useRouter } from 'next/navigation'
import { useTransition, type ReactNode } from 'react'
import { Button } from '@/components/ui/button'
import { Notice } from '@/components/ui/notice'

/** A page without its data: what still works meanwhile, and another try. */
export function ReadFailed({
  title = 'O banco não respondeu',
  children,
}: {
  title?: string
  children: ReactNode
}) {
  const router = useRouter()
  const [pending, startTransition] = useTransition()

  return (
    <Notice
      tone="error"
      title={title}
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
