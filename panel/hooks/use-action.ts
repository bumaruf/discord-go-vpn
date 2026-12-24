'use client'

import { unstable_rethrow } from 'next/navigation'
import { useTransition } from 'react'
import type { ActionResult } from '@/lib/action-result'
import { toastResult } from '@/lib/toast-result'

/** Runs an admin action and shows what came of it. */
export function useAction() {
  const [pending, startTransition] = useTransition()

  function run<Result extends ActionResult>(
    action: () => Promise<Result>,
    onSuccess?: (result: Extract<Result, { ok: true }>) => void,
  ) {
    startTransition(async () => {
      const result = await reach(action)
      toastResult(result)
      if (result.ok) onSuccess?.(result as Extract<Result, { ok: true }>)
    })
  }

  return { pending, run }
}

/** Without this, an action that loses the network replaces the whole page with an error. */
async function reach<Result extends ActionResult>(
  action: () => Promise<Result>,
): Promise<Result | { ok: false; error: string }> {
  try {
    return await action()
  } catch (error) {
    unstable_rethrow(error)
    console.error('the action did not reach the panel', error)
    return {
      ok: false,
      error: 'O painel não respondeu. Confira a internet e veja se a ação foi feita.',
    }
  }
}
