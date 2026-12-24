import type { LiveSnapshot, LiveSource } from './live-snapshot'
import { readLiveStream } from './live-stream'

/** Failures before the panel says the server is out instead of reconnecting. */
const FAILURES_BEFORE_OFFLINE = 3

/**
 * provisiond sends a snapshot every second. A server that loses power or network never closes the
 * connection, so only the silence tells.
 */
export const SILENCE_MS = 10_000

interface LiveHandlers {
  onSnapshot: (snapshot: LiveSnapshot) => void
  onSource: (source: LiveSource) => void
  /** The panel's session is over, and no retry brings it back. */
  onSignedOut: () => void
}

export interface LiveClient {
  /** Reconnects now instead of at the end of the backoff wait. */
  retry: () => void
  stop: () => void
}

class SignedOutError extends Error {}
class SilentError extends Error {}

/**
 * Streams snapshots straight from provisiond, without going through the panel's server or the
 * database, reconnecting with backoff until it is stopped.
 */
export function followLive({ onSnapshot, onSource, onSignedOut }: LiveHandlers): LiveClient {
  const stopped = new AbortController()
  let failures = 0
  let endWait = () => {}

  async function openStream(): Promise<void> {
    const attempt = new AbortController()
    const signal = AbortSignal.any([stopped.signal, attempt.signal])
    let timer: ReturnType<typeof setTimeout>
    const expectAnswer = () => {
      clearTimeout(timer)
      timer = setTimeout(() => attempt.abort(new SilentError()), SILENCE_MS)
    }

    try {
      expectAnswer()
      const ticketResponse = await fetch('/api/ticket', { signal })
      if ([401, 403].includes(ticketResponse.status)) throw new SignedOutError()
      if (!ticketResponse.ok) throw new Error('no ticket')
      const { ticket, url } = (await ticketResponse.json()) as { ticket: string; url: string }

      const response = await fetch(url, { headers: { Authorization: `Bearer ${ticket}` }, signal })
      if (!response.ok || !response.body) throw new Error(`stream refused: ${response.status}`)

      failures = 0
      onSource('live')

      const reader = response.body.pipeThrough(new TextDecoderStream()).getReader()
      let buffer = ''
      for (;;) {
        expectAnswer()
        const { done, value } = await reader.read()
        // provisiond ends the stream periodically to force a ticket renewal: this is normal.
        if (done) return

        const read = readLiveStream(buffer + value)
        buffer = read.rest
        read.snapshots.forEach((snapshot) => onSnapshot(snapshot))
      }
    } finally {
      clearTimeout(timer!)
    }
  }

  async function loop() {
    while (!stopped.signal.aborted) {
      try {
        await openStream()
      } catch (error) {
        if (stopped.signal.aborted) return
        if (error instanceof SignedOutError) return onSignedOut()
        failures = error instanceof SilentError ? FAILURES_BEFORE_OFFLINE : failures + 1
        onSource(failures >= FAILURES_BEFORE_OFFLINE ? 'offline' : 'connecting')
        console.debug('live stream unavailable', error)
      }
      if (stopped.signal.aborted) return
      await wait(failures === 0 ? 250 : Math.min(1000 * 2 ** Math.min(failures, 4), 10_000))
    }
  }

  function wait(ms: number): Promise<void> {
    return new Promise((resolve) => {
      const timer = setTimeout(resolve, ms)
      endWait = () => {
        clearTimeout(timer)
        resolve()
      }
    })
  }

  void loop()
  return {
    retry: () => endWait(),
    stop: () => {
      stopped.abort()
      endWait()
    },
  }
}
