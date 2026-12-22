import { useState } from 'react'
import { errorText } from '../api'

/** Runs what a button asks of Go, which keeps it pressed until it answers, and says why it failed. */
export function useAct() {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  async function act(call: () => Promise<unknown>, onDone?: () => void) {
    setBusy(true)
    setError('')
    try {
      await call()
      onDone?.()
    } catch (err) {
      setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }
  return { busy, error, act }
}
