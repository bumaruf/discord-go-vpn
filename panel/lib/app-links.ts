import { provisiondBaseUrl } from './env'

/** Where people download the app: the GitHub Releases the auto-update reads too. */
export const DOWNLOAD_URL = 'https://github.com/bumaruf/discord-go-vpn/releases/latest'

/**
 * A `govpn://` link the installed app opens. It carries the server's address, so an app pointed at
 * another server still lands on this one.
 */
export function appLink(kind: 'invite' | 'room', code: string): string {
  const base = provisiondBaseUrl()
  const host = base ? new URL(base).host : ''
  const query = host ? `?server=${encodeURIComponent(host)}` : ''
  return `govpn://${kind}/${encodeURIComponent(code)}${query}`
}
