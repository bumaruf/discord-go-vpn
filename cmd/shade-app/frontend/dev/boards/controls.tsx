import { Copy, Plus, Settings2 } from 'lucide-react'
import { useState } from 'react'
import { Button, IconButton } from '../../src/components/Button'
import { CodeBoxes } from '../../src/components/CodeBoxes'
import { Segmented } from '../../src/components/Segmented'
import { Switch, type SwitchState } from '../../src/components/Switch'
import { Tabs, tabId } from '../../src/components/Tabs'
import { TextField } from '../../src/components/TextField'
import type { Boards } from '../board'
import { Frame, Row } from '../Frame'

const states: SwitchState[] = ['off', 'connecting', 'on', 'error']

function LiveSwitch() {
  const [state, setState] = useState<SwitchState>('off')
  return <Switch label="Discord no túnel" state={state} onChange={(on) => setState(on ? 'on' : 'off')} />
}

function LiveLimit() {
  const [limit, setLimit] = useState(8)
  return (
    <>
      <span id="limit">Limite de pessoas</span>
      <Segmented
        mono
        labelledBy="limit"
        value={limit}
        onChange={setLimit}
        options={[2, 5, 8, 16, 32].map((n) => ({ value: n, label: String(n), disabled: n < 4 }))}
      />
    </>
  )
}

function LiveTabs() {
  const [tab, setTab] = useState<'send' | 'receive'>('send')
  return (
    <>
      <Tabs
        label="Enviar ou receber"
        panelId="files"
        value={tab}
        onChange={setTab}
        tabs={[
          { value: 'send', label: 'Enviar' },
          { value: 'receive', label: 'Receber' },
        ]}
      />
      <div id="files" role="tabpanel" aria-labelledby={tabId('files', tab)}>
        {tab === 'send' ? 'Solte arquivos ou pastas aqui' : 'Código de 4 dígitos'}
      </div>
    </>
  )
}

export default {
  switches: {
    render: () => (
      <Frame>
        <Row name="Switch">
          {states.map((state) => (
            <span key={state} className="flex items-center gap-1">
              <Switch label={state} state={state} onChange={() => {}} />
              {state}
            </span>
          ))}
          <Switch label="Travado" state="off" disabled onChange={() => {}} />
        </Row>
        <Row name="Switch, live">
          <LiveSwitch />
        </Row>
        <Row name="Segmented">
          <LiveLimit />
        </Row>
        <Row name="Tabs">
          <LiveTabs />
        </Row>
      </Frame>
    ),
  },
  buttons: {
    render: () => (
      <Frame>
        <Row name="Button variants">
          <Button>
            <Plus />
            Criar sala
          </Button>
          <Button variant="outline">Entrar com código</Button>
          <Button variant="ghost">Cancelar</Button>
          <Button variant="danger">Tirar</Button>
          <Button variant="danger-outline">Apagar sala</Button>
          <Button variant="danger-solid">Apagar sala</Button>
        </Row>
        <Row name="Button sizes">
          <Button size="xs">xs</Button>
          <Button size="sm">sm</Button>
          <Button size="md">md</Button>
          <Button size="lg">lg</Button>
          <Button disabled>primary</Button>
          <Button variant="outline" disabled>
            outline
          </Button>
        </Row>
        <Row name="IconButton">
          <IconButton label="Copiar">
            <Copy />
          </IconButton>
          <IconButton label="Gerenciar a sala" variant="outline" size="md">
            <Settings2 />
          </IconButton>
        </Row>
        <Row name="CodeBoxes">
          <CodeBoxes code="4821" />
        </Row>
      </Frame>
    ),
  },
  fields: {
    render: () => (
      <Frame>
        <div className="flex w-[340px] flex-col gap-4">
          <TextField label="E-mail" placeholder="voce@exemplo.com" error="" />
          <TextField label="E-mail" defaultValue="rafa.exemplo.com" error="Confira o e-mail: falta o @." />
          <TextField label="Nome" size="md" defaultValue="Sexta do Valheim" action={<Button variant="outline">Salvar</Button>} />
          <TextField label="Código da sala" size="code" placeholder="K7Q-4MX" hint="Colar o link da sala também vale." />
          <TextField label="Código de 4 dígitos" size="digits" placeholder="0000" />
        </div>
      </Frame>
    ),
  },
} satisfies Boards
