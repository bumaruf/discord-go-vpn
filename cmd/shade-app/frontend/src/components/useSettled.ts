import type { State } from '../api'
import { useLasting } from './useLasting'

// The app looks for the service every 3 s, which restarts into an update, and brings the rooms
// network up a moment after finding it.
const settleMs = 4500

/** Whether a missing service or network is worth a notice: it lasted, or needs the person to go on. */
export function useSettled(state: State | null): boolean {
  const network = state?.network.state
  const missing = useLasting(network === 'no_service', settleMs)
  const off = useLasting(network === 'off', settleMs)
  return missing || off || (state?.service_stopped ?? false)
}
