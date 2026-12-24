'use client'

import { useTransition } from 'react'
import type { ActionResult } from '@/lib/action-result'
import { toastResult } from '@/lib/toast-result'

/** Runs an admin action and shows what came of it. */
export function useAction() {
  const [pending, startTransition] = useTransition()
  const run = (action: () => Promise<ActionResult>, onSuccess?: () => void) =>
    startTransition(async () => {
      const result = await action()
      toastResult(result)
      if (result.ok) onSuccess?.()
    })
  return { pending, run }
}
