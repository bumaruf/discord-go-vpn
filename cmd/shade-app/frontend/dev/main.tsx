import '@fontsource-variable/geist'
import '@fontsource-variable/geist-mono'
import './boards.css'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { api } from '../src/api'
import { Toasts } from '../src/components/Toasts'
import { actor } from './actor'
import { boards } from './boards'
import { Index } from './Index'
import { sampleApi } from './samples'

const root = createRoot(document.getElementById('root')!)
const board = boards[new URLSearchParams(location.search).get('board') ?? '']

if (board) {
  Object.assign(api, sampleApi, board.api)
  root.render(
    <StrictMode>
      {board.render()}
      <Toasts />
    </StrictMode>,
  )
  // dev/capture.mjs waits for it.
  Object.assign(window, { boardReady: board.play?.(actor) ?? Promise.resolve() })
} else {
  root.render(<Index />)
}
