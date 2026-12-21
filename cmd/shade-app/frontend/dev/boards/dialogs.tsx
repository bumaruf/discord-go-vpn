import { useState, type ReactNode } from 'react'
import { Button } from '../../src/components/Button'
import { Drawer } from '../../src/components/Drawer'
import { Modal } from '../../src/components/Modal'
import { TextField } from '../../src/components/TextField'
import type { Board, Boards } from '../board'
import { Frame, Row } from '../Frame'

function Opener({ dialog }: { dialog: (close: () => void) => ReactNode }) {
  const [open, setOpen] = useState(false)
  return (
    <Frame>
      <Row name="The dialog gives the focus back to this button">
        <Button onClick={() => setOpen(true)}>Abrir</Button>
      </Row>
      {open && dialog(() => setOpen(false))}
    </Frame>
  )
}

const opened = (dialog: (close: () => void) => ReactNode): Board => ({
  render: () => <Opener dialog={dialog} />,
  play: (actor) => actor.click('Abrir'),
})

export default {
  form: opened((close) => (
    <Modal
      title="Criar sala"
      description="O convite já sai copiado."
      onClose={close}
      onSubmit={(e) => {
        e.preventDefault()
        close()
      }}
      actions={
        <>
          <Button variant="ghost" onClick={close}>
            Cancelar
          </Button>
          <Button type="submit">Criar sala</Button>
        </>
      }
    >
      <TextField label="Nome da sala" placeholder="Sexta do Valheim" autoFocus />
    </Modal>
  )),
  large: opened((close) => (
    <Modal size="lg" title="Entrar no celular" description="O celular entra na sua conta sem e-mail e sem senha." onClose={close}>
      <div className="h-[232px] rounded-xl border border-line-segment bg-surface-inset" />
    </Modal>
  )),
  drawer: opened((close) => (
    <Drawer title="Gerenciar Sexta do Valheim" onClose={close} footer={<Button variant="danger-outline">Apagar sala</Button>}>
      <TextField label="Nome" size="md" defaultValue="Sexta do Valheim" action={<Button variant="outline">Salvar</Button>} />
      {Array.from({ length: 12 }, (_, i) => (
        <div key={i} className="flex h-[46px] flex-none items-center border-b border-line-faint">
          Pessoa {i + 1}
        </div>
      ))}
    </Drawer>
  )),
} satisfies Boards
