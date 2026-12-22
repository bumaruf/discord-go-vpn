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

/** The largest file a browser that can't write to the disk may hold in memory. */
export const memoryLimit = 500 * 1024 * 1024

const block = 4 * 1024 * 1024

/**
 * Takes the file in as it comes and writes it in blocks. sink is { write(blob), close(), abort() };
 * say sends a message to the app, which sends no more than it knows to be written.
 */
export class Download {
  #size
  #sink
  #say
  #pending = []
  #pendingBytes = 0
  #received = 0
  #ended = false
  #writing = null
  #over = false
  #finish

  constructor({ size, sink, say }) {
    this.#size = size
    this.#sink = sink
    this.#say = say
    /** Settles when the file is whole on the sink, or with why it isn't: "disk" or "broken". */
    this.finished = new Promise((resolve) => (this.#finish = resolve))
  }

  get received() {
    return this.#received
  }

  chunk(data) {
    if (this.#over) return
    this.#pending.push(data)
    this.#pendingBytes += data.byteLength
    this.#received += data.byteLength
    if (this.#received > this.#size) this.stop('broken')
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

  async #writeAll() {
    let written = this.#received - this.#pendingBytes
    try {
      while (!this.#over && this.#pendingBytes >= (this.#ended ? 1 : block)) {
        const data = new Blob(this.#pending)
        this.#pending = []
        this.#pendingBytes = 0
        await this.#sink.write(data)
        written += data.size
        if (!this.#over) this.#say({ type: 'ack', bytes: written })
      }
      if (this.#over || !this.#ended) return
      if (written !== this.#size) {
        queueMicrotask(() => this.stop('broken'))
        return
      }
      await this.#sink.close()
      if (this.#over) return
      this.#over = true
      this.#say({ type: 'done' })
      this.#finish('done')
    } catch {
      // After this write is over, or stop would wait for itself.
      queueMicrotask(() => this.stop('disk'))
    }
  }
}

/** Writes to the file the person picked. */
export async function diskSink(handle) {
  const file = await handle.createWritable()
  return { write: (data) => file.write(data), close: () => file.close(), abort: () => file.abort() }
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
export function report({ outcome, size, received, seconds, connection, browser, publicAddress, sha256 }) {
  const lines = [['Resultado', outcome]]
  if (size !== undefined) lines.push(['Tamanho', formatBytes(size)])
  if (received && received !== size) lines.push(['Chegou', formatBytes(received)])
  if (received && seconds) lines.push(['Velocidade média', `${formatBytes(received / seconds)}/s`])
  lines.push(['Conexão', connections[connection] ?? 'nenhuma'])
  if (publicAddress !== undefined) lines.push(['Endereço público', publicAddress ? 'encontrado' : 'não encontrado'])
  lines.push(['Navegador', browser])
  if (sha256) lines.push(['SHA-256', sha256])
  return ['Shade, envio por link (experimental), quem baixa', ...lines.map(([name, value]) => `${name}: ${value}`)].join('\n')
}
