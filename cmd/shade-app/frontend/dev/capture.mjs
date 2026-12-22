// Captures boards at the app's window sizes, or at the ones given:
//   npm run capture -- [<board or prefix>...] [--out <dir>] [--size <w>x<h>]... [--reduced-motion]
// Uses Playwright's headless Chromium, or the one in CHROMIUM.
import { spawn } from 'node:child_process'
import { globSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { homedir } from 'node:os'
import { join, resolve } from 'node:path'
import { createInterface } from 'node:readline'
import { parseArgs } from 'node:util'
import { createServer } from 'vite'

// The window's (internal/window/size.go), and what it shrinks to on 1366x768 at 150%.
const sizesOfTheApp = JSON.parse(readFileSync(new URL('sizes.json', import.meta.url), 'utf8'))

const { values, positionals: wanted } = parseArgs({
  allowPositionals: true,
  options: {
    out: { type: 'string', default: 'dev/captures' },
    size: { type: 'string', multiple: true, default: sizesOfTheApp },
    'reduced-motion': { type: 'boolean', default: false },
  },
})

const sizes = values.size.map((size) => size.split('x').map(Number))
if (sizes.some(([width, height]) => !(width > 0 && height > 0))) throw new Error('--size takes <width>x<height>')

// In the page: the board is ready once its play ended and its entrances are over.
const settle = `(async () => {
  while (!window.boardReady) await new Promise((r) => setTimeout(r, 20))
  await window.boardReady
  await document.fonts.ready
  await new Promise((r) => setTimeout(r, 100))
  const entrances = document.getAnimations().filter((a) => a.effect.getComputedTiming().endTime !== Infinity)
  await Promise.allSettled(entrances.map((a) => a.finished))
})()`

const scrolls = `[...document.querySelectorAll('*')].some((el) =>
  el.scrollHeight > el.clientHeight + 1 && /auto|scroll/.test(getComputedStyle(el).overflowY))`

/** Starts the browser and speaks its DevTools protocol. */
async function launch() {
  const chromium =
    process.env.CHROMIUM ??
    globSync(join(homedir(), '.cache/ms-playwright/chromium_headless_shell-*/*/chrome-headless-shell')).at(-1)
  if (!chromium) throw new Error('no headless Chromium: npx playwright install chromium-headless-shell, or set CHROMIUM')

  const browser = spawn(chromium, ['--remote-debugging-port=0', '--hide-scrollbars'], { stdio: ['ignore', 'ignore', 'pipe'] })
  let address
  for await (const line of createInterface(browser.stderr)) {
    address = line.match(/DevTools listening on (ws:\S+)/)?.[1]
    if (address) break
  }
  if (!address) throw new Error(`${chromium} did not start`)

  const socket = new WebSocket(address)
  await new Promise((opened, failed) => {
    socket.onopen = opened
    socket.onerror = failed
  })
  const waiting = new Map()
  let last = 0
  socket.onmessage = ({ data }) => {
    const { id, result, error } = JSON.parse(data)
    waiting.get(id)?.(error ? Promise.reject(new Error(error.message)) : result)
    waiting.delete(id)
  }
  const send = (method, params = {}, sessionId) =>
    new Promise((answer) => {
      waiting.set(++last, answer)
      socket.send(JSON.stringify({ id: last, method, params, sessionId }))
    })
  return { send, close: () => browser.kill() }
}

const server = await createServer({ server: { port: 0, strictPort: false }, logLevel: 'warn' })
let browser
try {
  await server.listen()
  const { boards } = await server.ssrLoadModule('/dev/boards.ts')
  const ids = Object.keys(boards).filter((id) => wanted.length === 0 || wanted.some((w) => id.startsWith(w)))
  if (ids.length === 0) throw new Error(`no board starts with ${wanted.join(' or ')}`)

  browser = await launch()
  const out = resolve(values.out)
  mkdirSync(out, { recursive: true })
  for (const id of ids) {
    for (const [width, height] of sizes) {
      const { targetId } = await browser.send('Target.createTarget', { url: 'about:blank' })
      const { sessionId } = await browser.send('Target.attachToTarget', { targetId, flatten: true })
      const page = (method, params) => browser.send(method, params, sessionId)
      await page('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 1, mobile: false })
      if (values['reduced-motion'])
        await page('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] })
      await page('Page.navigate', { url: `http://127.0.0.1:${server.httpServer.address().port}/dev/?board=${id}` })
      const { exceptionDetails } = await page('Runtime.evaluate', { expression: settle, awaitPromise: true })
      if (exceptionDetails) throw new Error(`${id}: ${exceptionDetails.exception?.description ?? exceptionDetails.text}`)
      const { result: scrolling } = await page('Runtime.evaluate', { expression: scrolls })
      const { data } = await page('Page.captureScreenshot')
      await browser.send('Target.closeTarget', { targetId })

      const file = join(out, `${id.replace('/', '-')}-${width}x${height}.png`)
      writeFileSync(file, Buffer.from(data, 'base64'))
      console.log(file, scrolling.value ? '(scrolls)' : '')
    }
  }
} finally {
  browser?.close()
  await server.close()
}
