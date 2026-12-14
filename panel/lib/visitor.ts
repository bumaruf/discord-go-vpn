import 'server-only'

import { createHmac } from 'node:crypto'
import { headers } from 'next/headers'
import { panelSecret } from './env'
import { clientAddress } from './login-attempts'

/**
 * Unpadded base64url of HMAC-SHA256(secret, addr); must match `visitorSignature` in
 * internal/provisiond/httpapi/failures.go.
 */
export function visitorSignature(secret: string, addr: string): string {
  return createHmac('sha256', secret).update(addr).digest('base64url')
}

/**
 * Names the person in the browser to provisiond's public routes, which otherwise count every
 * visitor as the Worker's address. Empty without VPN_PANEL_SECRET or a known address.
 */
export async function visitorHeaders(): Promise<Record<string, string>> {
  const secret = panelSecret()
  if (!secret) return {}
  const addr = clientAddress({ headers: await headers() })
  if (addr === 'unknown') return {}
  return { 'X-Visitor-Addr': addr, 'X-Visitor-Signature': visitorSignature(secret, addr) }
}
