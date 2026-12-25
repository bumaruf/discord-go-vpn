'use client'

import { useRouter } from 'next/navigation'
import { useCallback, useEffect, useRef, useState } from 'react'
import { followLive, type LiveClient } from '@/lib/live-client'
import { EMPTY_SNAPSHOT, type LiveSource, type LiveSnapshot } from '@/lib/live-snapshot'

/** One minute of one-second samples. */
export const WINDOW_SIZE = 60

export interface ThroughputPoint {
  down: number
  up: number
}

export interface LiveState {
  /** The last one received, also while the stream is down. */
  snapshot: LiveSnapshot
  history: ThroughputPoint[]
  source: LiveSource
  retry: () => void
}

export function useLive(): LiveState {
  const [received, setReceived] = useState<Pick<LiveState, 'snapshot' | 'history'>>({
    snapshot: EMPTY_SNAPSHOT,
    history: [],
  })
  const [source, setSource] = useState<LiveSource>('connecting')
  const router = useRouter()
  const client = useRef<LiveClient | null>(null)

  useEffect(() => {
    const following = followLive({
      onSource: setSource,
      onSnapshot: (snapshot) =>
        setReceived(({ history }) => ({
          snapshot,
          history: [...history, { down: snapshot.down_bps, up: snapshot.up_bps }].slice(
            -WINDOW_SIZE,
          ),
        })),
      onSignedOut: () => router.replace('/login'),
    })
    client.current = following
    return () => following.stop()
  }, [router])

  const retry = useCallback(() => client.current?.retry(), [])

  return { ...received, source, retry }
}
