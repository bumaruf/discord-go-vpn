import { useEffect } from 'react'
import { App } from '../../src/App'
import { toast } from '../../src/components/toast'
import { me } from '../samples'
import type { Boards } from '../board'

const account = `Conta de ${me.nickname}: celular, configurações e sair`

function Copied() {
  useEffect(() => toast('Convite copiado'), [])
  return <App />
}

export default {
  menu: { render: () => <App />, play: (actor) => actor.click(account) },
  phone: {
    render: () => <App />,
    api: { createLoginQR: async () => ({ code: 'exemplo', expires_at: new Date(Date.now() + 118_000).toISOString() }) },
    play: async (actor) => {
      await actor.click(account)
      await actor.click('Entrar no celular')
    },
  },
  toast: { render: () => <Copied /> },
} satisfies Boards
