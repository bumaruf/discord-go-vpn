'use client'

import { useTransition } from 'react'
import type { ActionResult } from '@/lib/action-result'
import { toastResult } from '@/lib/toast-result'

/** Runs an admin action and shows what came of it. */
export function useAction() {
  const [pending, startTransition] = useTransition()
  const run = (action: () => Promise<ActionResult>) =>
    startTransition(async () => toastResult(await action()))
  return { pending, run }
}
