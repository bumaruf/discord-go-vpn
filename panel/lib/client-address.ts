/**
 * The visitor's address: `cf-connecting-ip`, which Cloudflare overwrites on every request. A client can put anything at
 * the start of `x-forwarded-for` there, so that header is only read off Cloudflare, by `next dev`.
 */
export function clientAddress(headers: Pick<Headers, 'get'>): string {
  const cloudflare = headers.get('cf-connecting-ip')
  if (cloudflare) return cloudflare

  const forwarded = headers.get('x-forwarded-for')?.split(',')[0]?.trim()
  return forwarded || headers.get('x-real-ip') || 'unknown'
}
