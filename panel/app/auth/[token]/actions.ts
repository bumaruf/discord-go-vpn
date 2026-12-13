'use server'

import { confirmLoginLink } from '@/lib/account-api'

export type ConfirmState = { done: boolean; error?: string }

/** The page only reads the request: a mail scanner that opens the link authorizes nothing. */
export async function confirmLogin(token: string): Promise<ConfirmState> {
  const result = await confirmLoginLink(token)
  return result.ok ? { done: true } : { done: false, error: result.error }
}
