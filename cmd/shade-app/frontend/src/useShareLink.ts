import { useEffect, useRef, useState } from 'react'
import { api, on, type ShareLink } from './api'
import { useAct } from './components/useAct'
import { withSample, type Sample } from './shareLink'

/** The share link Go has open, and what the person asks of it. */
export function useShareLink() {
  const [link, setLink] = useState<ShareLink | null>(null)
  const [samples, setSamples] = useState<Sample[]>([])
  const [collecting, setCollecting] = useState(false)
  const { busy, error, act } = useAct()
  const sent = useRef(0)

  useEffect(() => {
    // An event is newer than the first answer.
    let waiting = true
    const update = (next: ShareLink | null) => {
      waiting = false
      setLink(next)
      const now = next?.stage === 'sending' ? next.sent : -1
      const again = now < sent.current
      sent.current = now
      setSamples((before) => (now < 0 ? [] : withSample(again ? [] : before, { at: Date.now(), sent: now })))
    }
    api.currentShareLink().then((first) => waiting && update(first))
    const off = on<ShareLink | null>('share_link', update)
    return () => {
      waiting = false
      off()
    }
  }, [])

  async function start(paths: string[]) {
    setCollecting(true)
    try {
      await api.startShareLink(paths)
    } finally {
      setCollecting(false)
    }
  }

  return {
    link,
    samples,
    busy,
    /** Go is reading what will go in the link. */
    collecting,
    error,
    share: (paths: string[]) => act(() => start(paths)),
    /** Shares what the person picks in the system's dialog. */
    pick: () =>
      act(async () => {
        const paths = await api.pickFiles()
        if (paths.length) await start(paths)
      }),
    close: () => act(() => api.closeShareLink()),
  }
}
