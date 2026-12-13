import 'server-only'

import { headers } from 'next/headers'

/** The panel's own origin as the browser reached it, for links people open from elsewhere. */
export async function requestOrigin(): Promise<string> {
  const h = await headers()
  const host = h.get('x-forwarded-host') ?? h.get('host') ?? ''
  const proto = h.get('x-forwarded-proto') ?? 'https'
  return `${proto}://${host}`
}
