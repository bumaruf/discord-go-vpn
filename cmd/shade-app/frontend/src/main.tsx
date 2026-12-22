import '@fontsource-variable/geist'
import '@fontsource-variable/geist-mono'
import './app.css'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { App } from './App'
import { leaveBrowserOut } from './browser'
import { Toasts } from './components/Toasts'

leaveBrowserOut()

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
    <Toasts />
  </StrictMode>,
)
