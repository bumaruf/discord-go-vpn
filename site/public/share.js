import {
  answerMAC,
  Arrival,
  browserName,
  contentText,
  diskSink,
  Download,
  formatBytes,
  formatDuration,
  memoryLimit,
  memorySink,
  offerMAC,
  readLink,
  readMessage,
  report,
  say,
  serverFor,
} from '/share-link.js'

const stunServer = 'stun:stun.cloudflare.com:3478'
/** An offer goes with the addresses found by then. */
const gatherWait = 3000
/** The app gives up on its own side a little before. */
const connectWait = 28_000
/** How long a last message may take to leave before the connection closes. */
const goodbyeWait = 500
const speedWindow = 3000

// What style.css hides without a script shows, as main.js does it.
document.documentElement.dataset.system = 'share'
const $ = (id) => document.getElementById(id)
const canWriteToDisk = 'showSaveFilePicker' in window
const browser = browserName(navigator.userAgent)

/** Every way it ends: what the page says, whether trying again may help and what the report calls it. */
const endings = {
  done: { title: 'Pronto', outcome: 'chegou inteiro' },
  cancelled: { title: 'Download cancelado', text: 'O que já tinha baixado foi apagado.', retry: true, outcome: 'cancelado por quem baixa' },
  sender_cancelled: { title: 'Quem enviou encerrou o link', text: 'Peça outro link para baixar o arquivo.', outcome: 'cancelado por quem envia' },
  replaced: { title: 'O link foi aberto em outro lugar', text: 'Só uma página por vez recebe o arquivo.', retry: true, outcome: 'aberto em outro lugar' },
  file_changed: { title: 'O arquivo mudou no PC de quem enviou', text: 'Peça outro link: este era para o que havia antes.', outcome: 'o arquivo mudou' },
  no_path: {
    title: 'Não deu para conectar direto',
    text: 'A sua rede ou a de quem enviou não deixa os dois se conectarem. Outra rede pode resolver, como o Wi-Fi no lugar dos dados do celular.',
    retry: true,
    outcome: 'sem caminho direto',
  },
  dropped: {
    title: 'A conexão caiu',
    text: 'O PC de quem enviou saiu do ar, ou uma das redes caiu. O download recomeça do início.',
    retry: true,
    outcome: 'a conexão caiu',
  },
  stalled: {
    title: 'O download quase não avançava',
    text: 'Quase nada chegou ou foi gravado por alguns minutos, e o envio parou. Tente de novo, em outra rede se der. O download recomeça do início.',
    retry: true,
    outcome: 'o download quase não avançava',
  },
  disk: {
    title: 'Não deu para gravar o arquivo',
    text: 'Confira se há espaço e se dá para gravar na pasta escolhida.',
    retry: true,
    outcome: 'não deu para gravar',
  },
  broken: { title: 'O arquivo não chegou inteiro', text: 'O que chegou foi apagado. Tente de novo.', retry: true, outcome: 'chegou com o tamanho errado' },
  offline: { title: 'Quem enviou está offline', text: 'O Shade precisa estar aberto no PC dele. Avise e tente de novo.', retry: true, outcome: 'quem envia está offline' },
  gone: { title: 'Este link não vale mais', text: 'Ele foi encerrado ou venceu. Peça outro a quem enviou.', outcome: 'o link não existe mais' },
  busy: { title: 'Outra pessoa está baixando', text: 'O link atende um download por vez. Tente de novo daqui a pouco.', retry: true, outcome: 'ocupado com outro download' },
  wrong_link: { title: 'O link está incompleto', text: 'Copie o link inteiro da mensagem, até o último caractere, e abra de novo.', outcome: 'link incompleto' },
  failed: {
    title: 'O app de quem enviou não abriu a conexão',
    text: 'Tente de novo. Se continuar, peça outro link.',
    retry: true,
    outcome: 'o app não abriu a conexão',
  },
  crowded: { title: 'Tentativas demais', text: 'Espere um minuto e tente de novo.', retry: true, outcome: 'tentativas demais' },
  server: { title: 'Não deu para falar com o servidor', text: 'Confira a sua internet e tente de novo.', retry: true, outcome: 'servidor fora de alcance' },
  too_large: {
    title: 'Este navegador não guarda um arquivo deste tamanho',
    text: 'Abra o link no Chrome ou no Edge de um PC, que gravam direto no disco.',
    outcome: 'grande demais para o navegador',
  },
  unsupported: { title: 'Este navegador não recebe arquivos assim', text: 'Abra o link em um navegador atualizado.', outcome: 'navegador sem WebRTC' },
}

const refusals = { 403: 'wrong_link', 404: 'gone', 409: 'offline', 423: 'busy', 429: 'crowded', 502: 'failed', 503: 'crowded' }

let visit = null

/** Shows a step: its words and only the buttons it needs. */
function show(state, title, text, buttons = []) {
  $('card').dataset.state = state
  $('title').textContent = title
  $('text').textContent = text
  $('announcement').textContent = `${title}. ${text}`
  $('progress').hidden = state !== 'downloading'
  $('hash').hidden = true
  $('report-note').hidden = !buttons.includes('copy-report')
  const focused = document.activeElement
  for (const id of ['download-button', 'retry', 'cancel', 'copy-report']) $(id).hidden = !buttons.includes(id)
  // The button just pressed went away with its step.
  if (focused?.hidden) $('title').focus()
}

/** One try at the link, from the offer to its end. */
class Visit {
  details = { browser }
  #link
  #pc = new RTCPeerConnection({ iceServers: [{ urls: stunServer }] })
  #channel = this.#pc.createDataChannel('file')
  #request = new AbortController()
  #timeout
  #file
  #download
  #startedAt
  #arrival
  #sha256
  #samples = []
  #ended = false
  #picking = false

  constructor(link) {
    this.#link = link
    this.#channel.binaryType = 'arraybuffer'
    this.#channel.onmessage = ({ data }) => this.#hear(data)
    this.#channel.onclose = () => this.#lost()
    this.#pc.onconnectionstatechange = () => this.#pc.connectionState === 'failed' && this.#lost()
  }

  get downloading() {
    return this.#download !== undefined && !this.#ended
  }

  async connect() {
    show('connecting', 'Procurando o PC de quem enviou…', 'Leva alguns segundos.')
    this.#timeout = setTimeout(() => this.end('no_path'), connectWait)
    try {
      const offer = await this.#offer()
      const answer = await this.#ask(offer)
      if (!answer || this.#ended) return
      if (answer.mac !== (await answerMAC(this.#link.secret, offer, answer.sdp))) return this.end('wrong_link')
      if (!this.#ended) await this.#pc.setRemoteDescription({ type: 'answer', sdp: answer.sdp })
    } catch (err) {
      console.error(err)
      this.end('server')
    }
  }

  async #offer() {
    await this.#pc.setLocalDescription()
    await new Promise((resolve) => {
      if (this.#pc.iceGatheringState === 'complete') return resolve()
      this.#pc.onicegatheringstatechange = () => this.#pc.iceGatheringState === 'complete' && resolve()
      setTimeout(resolve, gatherWait)
    })
    const { sdp } = this.#pc.localDescription
    this.details.publicAddress = / typ srflx/.test(sdp)
    return sdp
  }

  async #ask(offer) {
    const response = await fetch(`${serverFor(location.hostname)}/v2/links/${this.#link.id}/offer`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ sdp: offer, mac: await offerMAC(this.#link.secret, offer) }),
      signal: this.#request.signal,
    })
    if (response.ok) return response.json()
    this.end(refusals[response.status] ?? 'server')
  }

  #hear(data) {
    if (this.#ended) return
    if (typeof data !== 'string') {
      this.#download?.chunk(data)
      this.#progress()
      return
    }
    const message = readMessage(data)
    if (message?.type === 'file' && !this.#file) this.#ready(message)
    else if (message?.type === 'end' && this.#download) {
      this.#sha256 = message.sha256
      this.#download.end()
    } else if (message?.type === 'stop') this.end(message.reason === 'cancelled' ? 'sender_cancelled' : message.reason)
    else this.end('failed')
  }

  #ready({ name, size, files, connection }) {
    clearTimeout(this.#timeout)
    this.#file = { name, size, files }
    Object.assign(this.details, { size, files, connection })
    if (!canWriteToDisk && size > memoryLimit) return this.end('too_large')
    show('ready', name, `${contentText(this.#file)}. Confira se é o que você esperava antes de baixar.`, ['download-button'])
  }

  /** Runs inside the click, which the picker requires. */
  async start() {
    if (this.#picking) return
    this.#picking = true
    let sink
    try {
      sink = canWriteToDisk
        ? await diskSink(await showSaveFilePicker({ suggestedName: this.#file.name }))
        : memorySink((file) => save(file, this.#file.name))
    } catch (err) {
      // Closing the picker leaves the button there.
      if (err.name !== 'AbortError') this.end('disk')
      return
    } finally {
      this.#picking = false
    }
    if (this.#ended) return sink.abort().catch(() => {})
    this.#download = new Download({ size: this.#file.size, sink, tell: (message) => this.#tell(message) })
    this.#download.finished.then((how) => this.end(how))
    this.#startedAt = performance.now()
    this.#arrival = new Arrival(this.#startedAt)
    show('downloading', this.#file.name, 'Deixe esta página aberta até acabar.', ['cancel'])
    this.#progress()
    this.#tell(say.start(browser))
  }

  #progress() {
    const now = performance.now()
    const received = this.#download?.received ?? 0
    this.#arrival?.note(received, now)
    const last = this.#samples.at(-1)
    if (last && now - last.at < 200 && received < this.#file.size) return
    this.#samples.push({ at: now, received })
    while (now - this.#samples[0].at > speedWindow && this.#samples.length > 2) this.#samples.shift()

    const { size } = this.#file
    const first = this.#samples[0]
    const speed = now > first.at ? (received - first.received) / ((now - first.at) / 1000) : 0
    const fraction = size === 0 ? 1 : received / size
    $('bar').value = fraction
    $('percent').textContent = `${Math.floor(fraction * 100)}%`
    $('speed').textContent = [
      `${formatBytes(received)} de ${formatBytes(size)}`,
      speed > 0 && `${formatBytes(speed)}/s`,
      speed > 0 && received < size && `faltam ${formatDuration((size - received) / speed)}`,
    ]
      .filter(Boolean)
      .join(' · ')
  }

  #tell(message) {
    if (this.#channel.readyState === 'open') this.#channel.send(JSON.stringify(message))
  }

  #lost() {
    // Before the file's name there was never a connection.
    if (!this.#file) return this.end('no_path')
    this.end(this.#arrival?.barelyMoved(this.#download.received, performance.now()) ? 'stalled' : 'dropped')
  }

  #finish(how) {
    this.#ended = true
    clearTimeout(this.#timeout)
    this.#request.abort()
    this.#download?.stop(how)
  }

  /** Ends the visit for good; how is a key of endings. */
  end(how) {
    // The file is all here: how its download finishes is what counts.
    if (this.#ended || this.#download?.closing) return
    this.#finish(how)
    if (['cancelled', 'disk', 'too_large'].includes(how)) this.#tell(say.stop(how, browser))
    setTimeout(() => this.#pc.close(), goodbyeWait)

    const ending = endings[how] ?? endings.dropped
    if (this.#download) {
      this.details.received = this.#download.received
      this.details.seconds = (performance.now() - this.#startedAt) / 1000
    }
    this.details.outcome = ending.outcome
    const text =
      how === 'done'
        ? `${this.#file.name} chegou inteiro${canWriteToDisk ? ' na pasta que você escolheu' : ' e está nos downloads do navegador'}.${this.#file.files ? ' Abra o .zip para tirar os arquivos dele.' : ''}`
        : ending.text
    show(how === 'done' ? 'done' : 'ended', ending.title, text, [...(ending.retry ? ['retry'] : []), 'copy-report'])
    $('hash').querySelector('code').textContent = this.#sha256 ?? ''
    $('hash').hidden = how !== 'done'
  }

  /** The page is going away: the app hears it now rather than when the connection times out. */
  leave() {
    if (this.#ended) return
    this.#finish('cancelled')
    this.#tell(say.stop('cancelled', browser))
    this.#pc.close()
  }
}

function save(file, name) {
  const url = URL.createObjectURL(file)
  const link = Object.assign(document.createElement('a'), { href: url, download: name })
  link.click()
  setTimeout(() => URL.revokeObjectURL(url), 60_000)
}

async function copyReport() {
  let copied = true
  try {
    await navigator.clipboard.writeText(report(visit.details))
  } catch {
    copied = false
  }
  $('copy-label').textContent = copied ? 'Copiado' : 'Não deu para copiar'
  $('announcement').textContent = copied ? 'Detalhes copiados.' : 'Não deu para copiar.'
  setTimeout(() => ($('copy-label').textContent = 'Copiar detalhes'), 2200)
}

function open() {
  const link = readLink(location.hash)
  const problem = !link ? 'wrong_link' : typeof RTCPeerConnection === 'undefined' ? 'unsupported' : null
  if (problem) {
    const { title, text, outcome } = endings[problem]
    visit = { details: { browser, outcome } }
    show('ended', title, text, problem === 'unsupported' ? ['copy-report'] : [])
    return
  }
  visit = new Visit(link)
  visit.connect()
}

$('download-button').addEventListener('click', () => visit.start())
$('cancel').addEventListener('click', () => visit.end('cancelled'))
$('retry').addEventListener('click', open)
$('copy-report').addEventListener('click', copyReport)
addEventListener('hashchange', () => {
  visit?.leave?.()
  open()
})
addEventListener('pagehide', () => visit?.leave?.())
// Back from the browser's cache, with the connection long gone.
addEventListener('pageshow', (event) => event.persisted && open())
addEventListener('beforeunload', (event) => visit?.downloading && event.preventDefault())
open()
