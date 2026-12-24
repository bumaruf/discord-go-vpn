import { formatVolume } from '@/lib/format'

/** "104 GB", or a dash for what used nothing or wasn't answered. */
export function formatUsage(bytes: number | undefined): string {
  if (!bytes) return '—'
  const { value, unit } = formatVolume(bytes)
  return `${value} ${unit}`
}
