import { toast } from './toast'
import { useCopy } from './useCopy'

/** Copies a room name or an IP and says whose it is: what is "Seu IP", "Nome de Lia". copied is the last one, for a moment. */
export function useCopyAddress() {
  const { copied, copy } = useCopy()
  async function copyAddress(address: string, what: string) {
    if (await copy(address, address)) toast(`${what} copiado: ${address}`)
  }
  return { copied, copyAddress }
}
