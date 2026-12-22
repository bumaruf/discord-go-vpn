import { useEffect, useRef, useState } from 'react'
import { api, errorText, on, type Transfer } from './api'
import { toast } from './components/toast'
import { sentence, sideTransfer, withSample, type Sample } from './transfer'

export type Side = 'send' | 'receive'

export type Transfers = {
  /** The side on screen. */
  side: Side
  show: (side: Side) => void
  sending?: Transfer
  receiving?: Transfer
  /** The progress of the last seconds, by transfer. */
  samples: Record<string, Sample[]>
  /** What a side was asked and Go has not answered yet, and why its last ask failed. */
  busy: Record<Side, boolean>
  error: Record<Side, string>
  send: (paths: string[]) => void
  /** Sends what the person picks in the system's dialog, which is open while picking. */
  pick: () => void
  picking: boolean
  /** Sends a stopped send's files again. */
  resend: (id: string) => void
  /** Takes an ended transfer off its side. */
  close: (side: Side, id: string) => void
  code: string
  setCode: (code: string) => void
  claim: () => void
}

const free = { send: false, receive: false }
const noError = { send: '', receive: '' }

/** Both sides of the files screen. It lives with the app, so leaving the screen loses nothing. */
export function useTransfers(loggedIn: boolean): Transfers {
  const [list, setList] = useState<Transfer[]>([])
  const [samples, setSamples] = useState<Record<string, Sample[]>>({})
  const [side, setSide] = useState<Side>('send')
  const [busy, setBusy] = useState(free)
  const [error, setError] = useState(noError)
  const [picking, setPicking] = useState(false)
  const [code, setCode] = useState('')

  const shown = useRef<Transfer[]>([])
  useEffect(() => {
    // An event is newer than the first answer.
    let waiting = true
    const update = (next: Transfer[]) => {
      waiting = false
      const cancelled = (t: Transfer) =>
        t.stage === 'cancelled' && shown.current.some((s) => s.id === t.id && s.stage !== 'cancelled')
      if (next.some(cancelled)) toast('Transferência cancelada')
      shown.current = next
      setList(next)
      setSamples((before) => sampled(before, next, Date.now()))
    }
    api.transfers().then((first) => waiting && update(first))
    const off = on<Transfer[] | null>('transfers', (next) => update(next ?? []))
    return () => {
      waiting = false
      off()
    }
  }, [])

  useEffect(() => {
    if (loggedIn) return
    setSide('send')
    setError(noError)
    setCode('')
  }, [loggedIn])

  async function ask(from: Side, call: () => Promise<unknown>) {
    setError((e) => ({ ...e, [from]: '' }))
    setBusy((b) => ({ ...b, [from]: true }))
    try {
      await call()
      if (from === 'receive') setCode('')
    } catch (err) {
      setError((e) => ({ ...e, [from]: sentence(errorText(err)) }))
    } finally {
      setBusy((b) => ({ ...b, [from]: false }))
    }
  }

  const send = (paths: string[]) => ask('send', () => api.sendFiles(paths))

  async function pick() {
    setPicking(true)
    try {
      const paths = await api.pickFiles()
      if (paths.length) send(paths)
    } catch (err) {
      setError((e) => ({ ...e, send: sentence(errorText(err)) }))
    } finally {
      setPicking(false)
    }
  }

  return {
    side,
    show: setSide,
    sending: sideTransfer(list, 'sender'),
    receiving: sideTransfer(list, 'receiver'),
    samples,
    busy,
    error,
    send,
    pick,
    picking,
    resend: (id) => ask('send', () => api.resendFiles(id)),
    close: (from, id) => {
      setError((e) => ({ ...e, [from]: '' }))
      api.dismissTransfer(id)
    },
    code,
    setCode: (next) => {
      setCode(next)
      setError((e) => ({ ...e, receive: '' }))
    },
    claim: () => ask('receive', () => api.claimTransfer(code)),
  }
}

function sampled(before: Record<string, Sample[]>, list: Transfer[], at: number): Record<string, Sample[]> {
  const moving = list.flatMap((t) => (t.stage === 'moving' && t.progress ? [{ id: t.id, done: t.progress.done }] : []))
  return Object.fromEntries(moving.map(({ id, done }) => [id, withSample(before[id] ?? [], { at, done })]))
}
