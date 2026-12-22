import { useEffect, useRef, useState } from 'react'
import { api, errorText, on, type ShareLink } from './api'
import { withSample, type Sample } from './transfer'

/** The share link Go has open, and what the person asks of it. */
export function useShareLink() {
  const [link, setLink] = useState<ShareLink | null>(null)
  const [samples, setSamples] = useState<Sample[]>([])
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const sent = useRef(0)

  useEffect(() => {
    // An event is newer than the first answer.
    let waiting = true
    const update = (next: ShareLink | null) => {
      waiting = false
      setLink(next)
      const done = next?.stage === 'sending' ? next.sent : -1
      const again = done < sent.current
      sent.current = done
      setSamples((before) => (done < 0 ? [] : withSample(again ? [] : before, { at: Date.now(), done })))
    }
    api.currentShareLink().then((first) => waiting && update(first))
    const off = on<ShareLink | null>('share_link', update)
    return () => {
      waiting = false
      off()
    }
  }, [])

  async function act(call: () => Promise<unknown>) {
    setBusy(true)
    setError('')
    try {
      await call()
    } catch (err) {
      setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }

  return {
    link,
    samples,
    busy,
    error,
    pick: () =>
      act(async () => {
        const path = await api.pickFile()
        if (path) await api.startShareLink(path)
      }),
    close: () => act(() => api.closeShareLink()),
  }
}
