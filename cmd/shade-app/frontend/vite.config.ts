import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { fileURLToPath } from 'node:url'
import { defineConfig, type Plugin } from 'vite'

const wailsPort = Number(process.env.WAILS_VITE_PORT)

/** npm run dev shows the boards in dev/, with samples for the Go side; vite build never sees them. */
const boards: Plugin = {
  name: 'boards',
  apply: 'serve',
  config: () => ({
    resolve: { alias: { '@wailsio/runtime': fileURLToPath(new URL('dev/runtime.ts', import.meta.url)) } },
  }),
  configureServer(server) {
    server.middlewares.use((req, res, next) => {
      if (req.url !== '/') return next()
      res.writeHead(302, { Location: '/dev/' }).end()
    })
  },
}

export default defineConfig({
  server: {
    host: '127.0.0.1',
    port: wailsPort || 9245,
    strictPort: true,
  },
  plugins: [react(), tailwindcss(), !wailsPort && boards],
})
