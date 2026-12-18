import { KeyRound, Plus } from 'lucide-react'
import type { Screen } from '../App'
import { Button } from './ui'

/** "Entrar com código" and "Criar sala", on the home and rooms screens. */
export function RoomActions({ go }: { go: (s: Screen) => void }) {
  return (
    <>
      <Button variant="outline" onClick={() => go({ name: 'new', mode: 'join' })}>
        <KeyRound />
        Entrar com código
      </Button>
      <Button onClick={() => go({ name: 'new', mode: 'create' })}>
        <Plus />
        Criar sala
      </Button>
    </>
  )
}
