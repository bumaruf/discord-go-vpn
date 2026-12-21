import { useEffect, useRef, useState } from 'react'
import { api } from '../api'

/** Copies text and remembers, for a moment, which thing was copied, so its button can say so. copy tells whether it did. */
export function useCopy(): { copied: string; copy: (what: string, text: string) => Promise<boolean> } {
  const [copied, setCopied] = useState('')
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined)
  useEffect(() => () => clearTimeout(timer.current), [])

  async function copy(what: string, text: string) {
    if (!(await api.copyText(text))) return false
    clearTimeout(timer.current)
    setCopied(what)
    timer.current = setTimeout(() => setCopied(''), 1800)
    return true
  }

  return { copied, copy }
}
