import 'server-only'

import { createHmac } from 'node:crypto'
import { headers } from 'next/headers'
import { clientAddress } from './client-address'
import { panelSecret } from './env'

export const VISITOR_ADDR_HEADER = 'X-Visitor-Addr'
export const VISITOR_SIGNATURE_HEADER = 'X-Visitor-Signature'

/** provisiond takes a signature for 5 minutes; one minute covers the request in flight. */
const SIGNATURE_TTL_SECONDS = 60

/**
 * `<exp>.` and the unpadded base64url HMAC-SHA256 of `visitor:<addr>:<exp>`, exp in Unix seconds;
 * must match `visitorSignature` in internal/provisiond/httpapi/visitor.go.
 */
export function visitorSignature(secret: string, addr: string, exp: number): string {
  const mac = createHmac('sha256', secret).update(`visitor:${addr}:${exp}`).digest('base64url')
  return `${exp}.${mac}`
}

/**
 * Names the person in the browser to provisiond's public routes, which otherwise count every
 * visitor as the Worker's address. Empty without VPN_PANEL_SECRET or a known address.
 */
export async function visitorHeaders(): Promise<Record<string, string>> {
  const secret = panelSecret()
  if (!secret) return {}
  const addr = clientAddress(await headers())
  if (addr === 'unknown') return {}
  const exp = Math.floor(Date.now() / 1000) + SIGNATURE_TTL_SECONDS
  return {
    [VISITOR_ADDR_HEADER]: addr,
    [VISITOR_SIGNATURE_HEADER]: visitorSignature(secret, addr, exp),
  }
}
