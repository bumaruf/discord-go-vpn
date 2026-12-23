// What the share page does without touching the page: the link, its signatures, the download over the
// data channel and the report. The app's side is internal/sharelink; testdata/contracts pins both.

const productionSite = 'shade.bumaruf.dev'
const productionServer = 'https://vpn-api.bumaruf.dev'
const previewServer = 'https://vpn-api-preview.bumaruf.dev'

/** The page's address decides the server, never the link: a link could name anyone's. */
export const serverFor = (hostname) => (hostname === productionSite ? productionServer : previewServer)

/** The id and the secret of "#<id>.<secret>", or null when the link came incomplete. */
export function readLink(hash) {
  const [, id, secret] = /^#([\w-]{22})\.([\w-]{43})$/.exec(hash) ?? []
  return id ? { id, secret } : null
}

function bytesOf(base64url) {
  const text = atob(base64url.replaceAll('-', '+').replaceAll('_', '/'))
  return Uint8Array.from(text, (c) => c.charCodeAt(0))
}

function base64urlOf(bytes) {
  return btoa(String.fromCharCode(...new Uint8Array(bytes)))
    .replaceAll('+', '-')
    .replaceAll('/', '_')
    .replaceAll('=', '')
}

async function mac(secret, message) {
  const key = await crypto.subtle.importKey('raw', bytesOf(secret), { name: 'HMAC', hash: 'SHA-256' }, false, ['sign'])
  return base64urlOf(await crypto.subtle.sign('HMAC', key, new TextEncoder().encode(message)))
}

export const offerMAC = (secret, offer) => mac(secret, `offer:${offer}`)
export const answerMAC = (secret, offer, answer) => mac(secret, `answer:${offer}\n${answer}`)

/** What the page says to the app. */
export const say = {
  start: (browser) => ({ type: 'start', browser }),
  ack: (bytes) => ({ type: 'ack', bytes }),
  done: () => ({ type: 'done' }),
  stop: (reason, browser) => ({ type: 'stop', browser, reason }),
}

/**
 * The name without what hides its real ending: control characters, and those that turn the direction
 * of the text, with which "fatura<turn>fdp.exe" reads as "faturaexe.pdf".
 */
const plainName = (name) => name.replace(/[\p{Cc}\u061c\u200e\u200f\u202a-\u202e\u2066-\u2069]/gu, '') || 'arquivo'

const isSize = (n) => Number.isSafeInteger(n) && n >= 0
const known = {
  file: ({ name, size, files = 1 }) => typeof name === 'string' && name !== '' && isSize(size) && isSize(files) && files > 0,
  end: ({ sha256 }) => /^[0-9a-f]{64}$/.test(sha256),
  stop: ({ reason }) => ['cancelled', 'replaced', 'file_changed', 'stalled'].includes(reason),
}

/** A message of the app, or null when it isn't one: whoever made the link may send anything. */
export function readMessage(text) {
  try {
    const message = JSON.parse(text)
    if (!Object.hasOwn(known, message?.type) || !known[message.type](message)) return null
    return message.type === 'file' ? { ...message, name: plainName(message.name) } : message
  } catch {
    return null
  }
}

/** The largest file a browser that can't write to the disk may hold in memory. */
export const memoryLimit = 500 * 1024 * 1024

const block = 4 * 1024 * 1024

// The app sends at most 16 MiB (internal/sharelink) the page hasn't written; one that sends more
// would fill the memory of whoever downloads.
const maxPending = 32 * 1024 * 1024

/**
 * Takes the file in as it comes and writes it in blocks. sink is { write(blob), close(), abort() };
 * tell sends a message to the app, which sends no more than it knows to be written.
 */
export class Download {
  #size
  #sink
  #tell
  #pending = []
  #pendingBytes = 0
  #received = 0
  #ended = false
  #writing = null
  #over = false
  #closing = false
  #finish

  constructor({ size, sink, tell }) {
    this.#size = size
    this.#sink = sink
    this.#tell = tell
    /** Settles when the file is whole on the sink, or with why it isn't: "disk" or "broken". */
    this.finished = new Promise((resolve) => (this.#finish = resolve))
  }

  /** Everything came and is being put in its place: too late to give up. */
  get closing() {
    return this.#closing
  }

  get received() {
    return this.#received
  }

  chunk(data) {
    if (this.#over) return
    this.#pending.push(data)
    this.#pendingBytes += data.byteLength
    this.#received += data.byteLength
    if (this.#received > this.#size || this.#pendingBytes > maxPending) this.stop('broken')
    else if (this.#pendingBytes >= block) this.#write()
  }

  /** The app sent everything. */
  end() {
    this.#ended = true
    this.#write()
  }

  /** Gives up, throwing away what was written; why is what finished says. */
  async stop(why) {
    if (this.#over) return
    this.#over = true
    this.#pending = []
    await this.#writing
    await this.#sink.abort().catch(() => {})
    this.#finish(why)
  }

  // One write at a time: whatever arrives meanwhile goes in the next.
  #write() {
    this.#writing ??= this.#writeAll().finally(() => (this.#writing = null))
  }

  /** About a block, even with more waiting, so that a slow disk still acknowledges often. */
  #nextBlock() {
    let count = 0
    for (let bytes = 0; count < this.#pending.length && bytes < block; count++) bytes += this.#pending[count].byteLength
    return this.#pending.splice(0, count)
  }

  async #writeAll() {
    let written = this.#received - this.#pendingBytes
    try {
      while (!this.#over && this.#pendingBytes >= (this.#ended ? 1 : block)) {
        const data = new Blob(this.#nextBlock())
        this.#pendingBytes -= data.size
        await this.#sink.write(data)
        written += data.size
        if (!this.#over) this.#tell(say.ack(written))
      }
      if (this.#over || !this.#ended) return
      if (written !== this.#size) {
        queueMicrotask(() => this.stop('broken'))
        return
      }
      this.#closing = true
      await this.#sink.close()
      this.#closing = false
      if (this.#over) return
      this.#over = true
      this.#tell(say.done())
      this.#finish('done')
    } catch {
      this.#closing = false
      // After this write is over, or stop would wait for itself.
      queueMicrotask(() => this.stop('disk'))
    }
  }
}

// Shorter than the app's, whose last bytes may still be on their way.
const slowWindow = 150_000
const slowAdvance = 512 * 1024
// After a silence this long it was the connection that fell, or this PC that slept.
const silence = 30_000

/** How the file came over the last minutes; its numbers follow internal/sharelink/pace.go. */
export class Arrival {
  #samples

  constructor(now) {
    this.#samples = [{ at: now, received: 0 }]
  }

  note(received, now) {
    // One every 5 s, and always the latest.
    if (now - this.#samples.at(-2)?.at < 5000) this.#samples.pop()
    this.#samples.push({ at: now, received })
    while (this.#samples[1]?.at <= now - slowWindow) this.#samples.shift()
  }

  /**
   * Whether the file had barely been coming when the connection ended: on such a network the app's
   * "stalled" waits behind the file and doesn't arrive.
   */
  barelyMoved(received, now) {
    if (now - this.#samples.at(-1).at > silence) return false
    const from = this.#samples.findLast(({ at }) => at <= now - slowWindow)
    return from !== undefined && received - from.received < slowAdvance
  }
}

/** Writes to the file the person picked. */
export async function diskSink(handle) {
  const file = await handle.createWritable()
  return {
    write: (data) => file.write(data),
    close: () => file.close(),
    abort: async () => {
      await file.abort()
      // The picker left an empty file where this one would go.
      if ((await handle.getFile()).size === 0) await handle.remove?.()
    },
  }
}

/** Keeps the file in memory and hands it to save whole. */
export function memorySink(save) {
  let parts = []
  return {
    write: async (data) => void parts.push(data),
    close: async () => {
      save(new Blob(parts, { type: 'application/octet-stream' }))
      parts = []
    },
    abort: async () => void (parts = []),
  }
}

/** The browser and its system, such as "Chrome 143, Windows". */
export function browserName(userAgent) {
  const browsers = [
    ['Edge', /Edg(?:A|iOS)?\/(\d+)/],
    ['Opera', /OPR\/(\d+)/],
    ['Samsung Internet', /SamsungBrowser\/(\d+)/],
    ['Firefox', /(?:Firefox|FxiOS)\/(\d+)/],
    ['Chrome', /(?:Chrome|CriOS)\/(\d+)/],
    ['Safari', /Version\/(\d+).*Safari/],
  ]
  const systems = [
    ['Android', /Android/],
    ['iOS', /iPhone|iPad/],
    ['Windows', /Windows/],
    ['macOS', /Mac OS/],
    ['Linux', /Linux/],
  ]
  const [name, version] = browsers
    .map(([name, pattern]) => [name, pattern.exec(userAgent)?.[1]])
    .find(([, version]) => version) ?? ['Outro navegador', '']
  const system = systems.find(([, pattern]) => pattern.test(userAgent))?.[0] ?? 'outro sistema'
  return `${[name, version].filter(Boolean).join(' ')}, ${system}`
}

const units = ['B', 'kB', 'MB', 'GB', 'TB']

/** A size as the app writes it: "3,42 MB". */
export function formatBytes(bytes) {
  let n = bytes
  let unit = 0
  while (unit < units.length - 1 && n >= 1024) {
    n /= 1024
    unit++
  }
  const digits = unit === 0 ? 0 : n < 10 ? 2 : n < 100 ? 1 : 0
  return `${n.toLocaleString('pt-BR', { minimumFractionDigits: digits, maximumFractionDigits: digits })} ${units[unit]}`
}

const fileCount = (n) => `${n.toLocaleString('pt-BR')} ${n === 1 ? 'arquivo' : 'arquivos'}`

/** Under the name: "1,40 GB", or what is in the .zip the app makes of a folder or several files. */
export const contentText = ({ size, files }) =>
  files ? `Um .zip com ${fileCount(files)}, ${formatBytes(size)}` : formatBytes(size)

export function formatDuration(seconds) {
  if (seconds < 60) return `${Math.max(1, Math.round(seconds))} s`
  if (seconds < 3600) return `${Math.round(seconds / 60)} min`
  return `${Math.floor(seconds / 3600)} h ${Math.round((seconds % 3600) / 60)} min`
}

const connections = {
  lan_ipv4: 'rede local, IPv4',
  lan_ipv6: 'rede local, IPv6',
  internet_ipv4: 'internet, IPv4',
  internet_ipv6: 'internet, IPv6',
}

/** What a person who tests may send on: no name, address or link in it. */
export function report({ outcome, size, files, received, seconds, connection, browser, publicAddress }) {
  const lines = [['Resultado', outcome]]
  if (size !== undefined) lines.push(['Tamanho', formatBytes(size)])
  if (files) lines.push(['Conteúdo', `.zip com ${fileCount(files)}`])
  if (received && received !== size) lines.push(['Chegou', formatBytes(received)])
  if (received && seconds) lines.push(['Velocidade média', `${formatBytes(received / seconds)}/s`])
  lines.push(['Conexão', Object.hasOwn(connections, connection) ? connections[connection] : 'nenhuma'])
  if (publicAddress !== undefined) lines.push(['Endereço público', publicAddress ? 'encontrado' : 'não encontrado'])
  lines.push(['Navegador', browser])
  return ['Shade, envio por link (experimental), quem baixa', ...lines.map(([name, value]) => `${name}: ${value}`)].join('\n')
}
