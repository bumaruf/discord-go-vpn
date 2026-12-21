import { useEffect, useState } from 'react'
import { api, errorText, type State } from '../api'
import { askTunnel, settleAsk, tunnelStatus, type TunnelAsk, type TunnelStatus } from '../home'

// A start the service began and failed between two renders leaves nothing to settle the ask.
const startMs = 5000

/** Discord's tunnel as the home screen shows it, which follows a click before the service answers. */
export function useTunnel(state: State): { tunnel: TunnelStatus; turn: (on: boolean) => void } {
  const [asked, setAsk] = useState<TunnelAsk | null>(null)
  const [callError, setCallError] = useState('')
  const [phase, setPhase] = useState(state.discord.phase)

  const ask = settleAsk(asked, state)
  if (ask !== asked) setAsk(ask)
  if (phase !== state.discord.phase) {
    setPhase(state.discord.phase)
    setCallError('')
  }

  const starting = ask !== null && !ask.stopping
  useEffect(() => {
    if (!starting) return
    const timer = setTimeout(() => setAsk(null), startMs)
    return () => clearTimeout(timer)
  }, [starting])

  async function turn(on: boolean) {
    setCallError('')
    setAsk(askTunnel(ask, on, state))
    try {
      await (on ? api.discordConnect() : api.discordDisconnect())
    } catch (err) {
      setAsk(null)
      setCallError(errorText(err))
    }
  }

  return { tunnel: tunnelStatus(state, { ask, callError }), turn }
}
