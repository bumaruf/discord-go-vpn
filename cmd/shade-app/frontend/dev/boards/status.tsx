import { RotateCw } from 'lucide-react'
import { Button } from '../../src/components/Button'
import { Eclipse, EclipseSign } from '../../src/components/Eclipse'
import { EmptyState } from '../../src/components/EmptyState'
import { Measure } from '../../src/components/Measure'
import { Notice } from '../../src/components/Notice'
import { Spinner } from '../../src/components/Spinner'
import { toast } from '../../src/components/toast'
import type { Boards } from '../board'
import { Frame, Row } from '../Frame'

export default {
  eclipse: {
    render: () => (
      <Frame>
        <Row name="Eclipse: off, connecting, on, error">
          <Eclipse state="off" />
          <Eclipse state="connecting" />
          <Eclipse state="on" />
          <Eclipse state="error" />
        </Row>
        <Row name="EclipseSign">
          <EclipseSign />
        </Row>
        <Row name="Measure">
          <Measure kind="rtt" value="38 ms" />
          <Measure kind="download" value="1,2 Mb/s" />
          <Measure kind="upload" value="340 kb/s" />
        </Row>
        <Row name="Spinner">
          <Spinner />
          Procurando a sala…
        </Row>
      </Frame>
    ),
  },
  notices: {
    render: () => (
      <Frame>
        <Notice
          tone="danger"
          title="O serviço do Shade está parado neste PC"
          action={
            <Button size="sm">
              <RotateCw />
              Reiniciar serviço
            </Button>
          }
        >
          Ele para ao terminar uma atualização. Reinicie para ligar o Discord e as salas.
        </Notice>
        <Notice tone="warning" title="O Shade mudou.">
          Agora cada pessoa tem a sua conta. Peça a quem te convidou um link para criar a sua.
        </Notice>
      </Frame>
    ),
  },
  empty: {
    render: () => (
      <div className="flex h-full">
        <EmptyState
          title="Nenhuma sala ainda"
          actions={
            <>
              <Button>Criar sala</Button>
              <Button variant="outline">Entrar com código</Button>
            </>
          }
        >
          Uma sala é uma rede só sua com os amigos: cada um ganha um IP para jogar junto como se estivesse na mesma casa.
        </EmptyState>
      </div>
    ),
  },
  toast: {
    render: () => (
      <Frame>
        <Row name="toast()">
          <Button onClick={() => toast('Código copiado. Mande para quem vai receber.')}>Copiar código</Button>
        </Row>
      </Frame>
    ),
    play: (actor) => actor.click('Copiar código'),
  },
} satisfies Boards
