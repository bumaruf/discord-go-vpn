import { volumeText } from '@/lib/format'

/** "104 GB", or a dash for what used nothing or wasn't answered. */
export function formatUsage(bytes: number | undefined): string {
  return bytes ? volumeText(bytes) : '—'
}
