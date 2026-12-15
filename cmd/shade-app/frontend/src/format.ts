const decimal = new Intl.NumberFormat('pt-BR', { maximumFractionDigits: 1 })

/** Bytes per second as bits, like the panel's charts: "1,2 Mb/s". */
export function formatRate(bytesPerSec: number): string {
  const bits = bytesPerSec * 8
  if (bits >= 1e9) return `${decimal.format(bits / 1e9)} Gb/s`
  if (bits >= 1e6) return `${decimal.format(bits / 1e6)} Mb/s`
  return `${Math.round(bits / 1e3)} kb/s`
}

const volumeUnits = ['B', 'kB', 'MB', 'GB', 'TB']

/** A size in bytes as internal/ui's FormatVolume says it: "3,4 MB". */
export function formatBytes(bytes: number): string {
  let n = bytes
  let unit = 0
  while (unit < volumeUnits.length - 1 && n >= 1024) {
    n /= 1024
    unit++
  }
  const digits = unit === 0 ? 0 : n < 10 ? 2 : n < 100 ? 1 : 0
  return `${n.toLocaleString('pt-BR', { minimumFractionDigits: digits, maximumFractionDigits: digits })} ${volumeUnits[unit]}`
}

export function fileCount(n: number): string {
  return n === 1 ? '1 arquivo' : `${n} arquivos`
}

/** "há 42 min", for how long something has been up. */
export function since(iso: string | undefined, now = Date.now()): string {
  if (!iso) return ''
  const mins = Math.max(0, Math.floor((now - Date.parse(iso)) / 60000))
  if (mins < 1) return 'agora'
  if (mins < 60) return `há ${mins} min`
  const hours = Math.floor(mins / 60)
  if (hours < 24) return `há ${hours} h`
  return `há ${Math.floor(hours / 24)} d`
}

/** A short age for the activity list: "agora", "3 min", "ontem". */
export function age(iso: string, now = Date.now()): string {
  const mins = Math.max(0, Math.floor((now - Date.parse(iso)) / 60000))
  if (mins < 1) return 'agora'
  if (mins < 60) return `${mins} min`
  const hours = Math.floor(mins / 60)
  if (hours < 24) return `${hours} h`
  if (hours < 48) return 'ontem'
  return new Date(iso).toLocaleDateString('pt-BR', { day: 'numeric', month: 'short' })
}

/** Room codes are shown split in two halves, K7Q-4MX, and typed in any form. */
export function showCode(code: string): string {
  const c = cleanCode(code)
  return c.length > 3 ? `${c.slice(0, 3)}-${c.slice(3)}` : c
}

export function cleanCode(code: string): string {
  return code.toUpperCase().replace(/[^A-Z0-9]/g, '')
}

const eventText: Record<string, (e: { target?: string; detail?: string }) => string> = {
  created: () => 'criou a sala',
  joined: () => 'entrou',
  left: () => 'saiu',
  kicked: (e) => `tirou ${e.target ?? 'alguém'}`,
  renamed: (e) => `renomeou para ${e.detail ?? ''}`,
  limit_changed: (e) => `mudou o limite para ${e.detail ?? ''}`,
  code_rotated: () => 'trocou o código',
  transferred: (e) => `passou a sala para ${e.target ?? 'alguém'}`,
}

/** One line of activity, without the actor and the room, which the list shows apart. */
export function eventVerb(kind: string, target?: string, detail?: string): string {
  return (eventText[kind] ?? (() => kind))({ target, detail })
}
