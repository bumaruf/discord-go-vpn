import { useEffect, useRef, useState } from 'react'
import { api } from '../api'
import { toast } from './toast'

/** Copies text and remembers, for a moment, which thing was copied, so its button can say so. */
export function useCopy(): { copied: string; copy: (what: string, text: string) => Promise<boolean> } {
  const [copied, setCopied] = useState('')
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined)
  useEffect(() => () => clearTimeout(timer.current), [])

  async function copy(what: string, text: string) {
    if (!(await api.copyText(text).catch(() => false))) {
      toast('Não deu para copiar. Tente de novo.', 'news')
      return false
    }
    clearTimeout(timer.current)
    setCopied(what)
    timer.current = setTimeout(() => setCopied(''), 1800)
    return true
  }

  return { copied, copy }
}
