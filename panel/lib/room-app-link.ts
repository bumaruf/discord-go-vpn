import { provisiondBaseUrl } from './env'

/**
 * The `shade://` link that opens a room in the installed app. It carries the server's address, so
 * an app pointed at another server still lands on this one.
 */
export function roomAppLink(code: string): string {
  const base = provisiondBaseUrl()
  const host = base ? new URL(base).host : ''
  const query = host ? `?server=${encodeURIComponent(host)}` : ''
  return `shade://room/${encodeURIComponent(code)}${query}`
}
