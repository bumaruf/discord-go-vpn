'use client'

import { useRouter } from 'next/navigation'
import { useEffect, useRef } from 'react'
import type { LiveSource } from '@/lib/live-snapshot'

const REFRESH_MS = 60_000

/**
 * Reads the page's data again every minute while someone looks at it, and as soon as the server is
 * back. Only while it answers: a read that fails would erase what is on screen.
 */
export function useKeepFresh(source: LiveSource) {
  const router = useRouter()
  const wasOffline = useRef(false)

  useEffect(() => {
    if (source === 'offline') wasOffline.current = true
    if (source !== 'live') return
    if (wasOffline.current) router.refresh()
    wasOffline.current = false

    let refreshedAt = Date.now()
    function refreshIfOld() {
      if (document.hidden || Date.now() - refreshedAt < REFRESH_MS) return
      refreshedAt = Date.now()
      router.refresh()
    }
    const timer = setInterval(refreshIfOld, 5_000)
    document.addEventListener('visibilitychange', refreshIfOld)
    return () => {
      clearInterval(timer)
      document.removeEventListener('visibilitychange', refreshIfOld)
    }
  }, [source, router])
}
