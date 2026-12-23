// The share page in a real Chromium, against the real Go sender and the real routes:
//   npm run e2e
//   SHARE_SIZE=1073741824 node --test --test-name-pattern=whole share.e2e.mjs   a large file and the memory of both sides
//   SHARE_SIZE=5368709120 node --test --test-name-pattern=folder share.e2e.mjs   the same in a .zip, past zip64's 4 GB
// Uses Playwright's Chromium, or the one in CHROMIUM. The page comes from wrangler, so its headers
// are the published ones; everything it leaves behind goes with a temporary folder.
import assert from 'node:assert/strict'
import { execFileSync, spawn } from 'node:child_process'
import { createHash, randomFillSync } from 'node:crypto'
import { createReadStream, globSync, linkSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, statSync, utimesSync, writeFileSync } from 'node:fs'
import { open } from 'node:fs/promises'
import { homedir, tmpdir } from 'node:os'
import { join, relative } from 'node:path'
import { createInterface } from 'node:readline'
import { after, before, test } from 'node:test'
import { chromium } from 'playwright-core'

const MB = 1024 * 1024
const size = Number(process.env.SHARE_SIZE ?? 40 * MB)
const sitePort = 8799
const site = `http://localhost:${sitePort}`
const executablePath =
  process.env.CHROMIUM ?? globSync(join(homedir(), '.cache/ms-playwright/chromium-*/chrome-linux*/chrome')).at(-1)

const dir = mkdtempSync(join(process.env.SHARE_DIR ?? tmpdir(), 'share-e2e-'))
const file = join(dir, 'férias na praia.bin')
let sender, wrangler, serverPort
const events = []
let fragment

async function until(what, find, patience = 30_000) {
  for (const start = Date.now(); Date.now() - start < patience; ) {
    const found = await find()
    if (found) return found
    await new Promise((resolve) => setTimeout(resolve, 50))
  }
  throw new Error(`never happened: ${what}`)
}

const heard = (event) => until(event, () => events.find((e) => e.event === event))

/** Ends the link of the last test and starts one for this, of the file or of these paths. */
async function newLink(...paths) {
  events.length = 0
  sender.stdin.write(`${paths.length ? JSON.stringify(paths) : ''}\n`)
  fragment = (await heard('ready')).fragment
  // What the last link said while it ended came first.
  events.splice(0, events.findIndex((e) => e.event === 'ready') + 1)
}

async function hashOf(path) {
  const hash = createHash('sha256')
  for await (const chunk of createReadStream(path)) hash.update(chunk)
  return hash.digest('hex')
}

before(async () => {
  assert.ok(executablePath, 'no Chromium: npx playwright-core install chromium, or set CHROMIUM')
  const out = await open(file, 'w')
  const block = Buffer.alloc(16 * MB)
  for (let left = size; left > 0; left -= block.length) await out.write(randomFillSync(block), 0, Math.min(left, block.length))
  await out.close()

  const binary = join(dir, 'sharesender')
  await new Promise((done, failed) =>
    spawn('go', ['build', '-o', binary, './e2e/sharesender'], { cwd: join(import.meta.dirname, '..'), stdio: 'inherit' }).on(
      'exit',
      (code) => (code === 0 ? done() : failed(new Error('go build failed'))),
    ),
  )
  sender = spawn(binary, [file], { stdio: ['pipe', 'pipe', 'inherit'] })
  createInterface(sender.stdout).on('line', (line) => events.push(JSON.parse(line)))
  serverPort = (await heard('server')).port
  await heard('ready')

  wrangler = spawn('npx', ['wrangler', 'dev', '--port', String(sitePort), '--ip', '127.0.0.1'], {
    cwd: import.meta.dirname,
    stdio: 'ignore',
    detached: true,
  })
  await until('wrangler up', () => fetch(site).then((r) => r.ok, () => false), 60_000)
})

after(() => {
  sender?.stdin.end()
  if (wrangler) process.kill(-wrangler.pid)
  rmSync(dir, { recursive: true, force: true })
})

/** A Chromium of its own, whose DNS takes the preview server to the sender's. */
async function browse(t, { disk = true, width = 1100, height = 900 } = {}) {
  const profile = mkdtempSync(join(dir, 'profile-'))
  const context = await chromium.launchPersistentContext(profile, {
    executablePath,
    headless: true,
    viewport: { width, height },
    acceptDownloads: true,
    args: [`--host-resolver-rules=MAP vpn-api-preview.bumaruf.dev 127.0.0.1:${serverPort}`, '--ignore-certificate-errors'],
  })
  t.after(() => context.close())
  // Nothing headless drives the system's file picker. OPFS hands out the same kind of handle, whose
  // writes go through the same stream to a file of the profile.
  await context.addInitScript((disk) => {
    if (!disk) return delete window.showSaveFilePicker
    window.showSaveFilePicker = async ({ suggestedName }) => {
      window.suggestedName = suggestedName
      return (await navigator.storage.getDirectory()).getFileHandle('received', { create: true })
    }
  }, disk)
  const page = context.pages()[0]
  const problems = []
  page.on('console', (m) => m.type() === 'error' && problems.push(m.text()))
  page.on('pageerror', (e) => problems.push(String(e)))
  return { page, context, profile, problems }
}

const title = (page, text, timeout = 35_000) => page.getByRole('heading', { name: text, exact: true }).waitFor({ timeout })
const name = 'férias na praia.bin'

const rssOf = (pid) => Number(/VmRSS:\s+(\d+)/.exec(readFileSync(`/proc/${pid}/status`, 'utf8'))[1]) * 1024

/** The bytes the processes of the tab, the browser and the sender hold. */
async function memory(context) {
  const cdp = await context.browser()?.newBrowserCDPSession()
  if (!cdp) return null
  const { processInfo } = await cdp.send('SystemInfo.getProcessInfo')
  await cdp.detach()
  const rss = (type) =>
    processInfo
      .filter((p) => p.type === type)
      .reduce((sum, { id }) => {
        try {
          return sum + rssOf(id)
        } catch {
          return sum
        }
      }, 0)
  return { tab: rss('renderer'), browser: rss('browser'), sender: rssOf(sender.pid) }
}

/** Downloads the link's content, called called, to a file it returns, checking that no side holds much of it. */
async function download(t, called) {
  const { page, context, profile, problems } = await browse(t)
  await page.goto(`${site}/share#${fragment}`)
  await title(page, called)
  assert.equal((await heard('opened')).event, 'opened')
  const samples = [await memory(context)]
  const offered = await page.locator('#text').textContent()
  await page.getByRole('button', { name: 'Baixar' }).click()
  const deadline = 15 * 60_000
  const done = title(page, 'Pronto', deadline).then(() => true)
  await until('the end', async () => {
    samples.push(await memory(context))
    return Promise.race([done, new Promise((resolve) => setTimeout(resolve, 250, false))])
  }, deadline)

  const ended = await heard('ended')
  assert.equal(ended.outcome, 'done')
  assert.match(ended.browser, /^Chrome \d+, Linux$/)
  const received = globSync(join(profile, '**/File System/**/*')).find((f) => statSync(f).isFile() && statSync(f).size === ended.bytes)
  assert.ok(received, 'no received file of the right size')
  assert.equal(await page.evaluate(() => window.suggestedName), called)
  assert.deepEqual(problems, [])

  const known = samples.filter(Boolean)
  if (known.length) {
    const peak = (key) => Math.round(Math.max(...known.map((s) => s[key])) / MB)
    const mb = ended.bytes / MB
    t.diagnostic(
      `${mb.toFixed(1)} MB in ${ended.seconds.toFixed(1)} s: ${(mb / ended.seconds).toFixed(0)} MB/s over ${ended.connection}; ` +
        `peak memory: tab ${peak('tab')} MB, browser ${peak('browser')} MB, sender ${peak('sender')} MB`,
    )
    for (const key of ['tab', 'sender']) {
      const overTime = known.filter((_, i) => i % Math.ceil(known.length / 20) === 0).map((s) => Math.round(s[key] / MB))
      t.diagnostic(`${key} memory over time (MB): ${overTime.join(' ')}`)
      const growth = peak(key) - Math.round(known[0][key] / MB)
      assert.ok(growth < 250, `the ${key} grew by ${growth} MB`)
    }
  }
  return { received, bytes: ended.bytes, offered, page }
}

test('a file arrives whole, with no side holding much of it', async (t) => {
  await newLink()
  const { received, bytes } = await download(t, name)
  assert.equal(bytes, size)
  assert.equal(await hashOf(received), await hashOf(file))
})

/** The hash of each file under root, by its path there. */
async function hashesOf(root) {
  const files = readdirSync(root, { recursive: true, withFileTypes: true }).filter((f) => f.isFile())
  const all = await Promise.all(
    files.map(async (f) => [relative(root, join(f.parentPath, f.name)), await hashOf(join(f.parentPath, f.name))]),
  )
  return Object.fromEntries(all.sort(([a], [b]) => (a < b ? -1 : 1)))
}

/** Takes a received .zip apart with a program that isn't ours, which checks every CRC. */
async function unzipped(zip) {
  const out = mkdtempSync(join(dir, 'unzipped-'))
  execFileSync('unzip', ['-q', zip, '-d', out], { stdio: ['ignore', 'inherit', 'inherit'] })
  return hashesOf(out)
}

test('a folder arrives as a .zip that unzips to the same files', async (t) => {
  const root = mkdtempSync(join(dir, 'picked-'))
  const folder = join(root, 'férias 2026')
  mkdirSync(join(folder, 'praia', 'manhã'), { recursive: true })
  linkSync(file, join(folder, 'a filme.bin'))
  writeFileSync(join(folder, 'praia', 'depois do filme.txt'), 'o mar')
  writeFileSync(join(folder, 'praia', 'manhã', 'vazio'), '')
  await newLink(folder)
  const { received, offered, page } = await download(t, 'férias 2026.zip')
  assert.match(offered, /^Um \.zip com 3 arquivos, /)
  assert.match(await page.locator('#text').textContent(), /Abra o \.zip/)
  assert.deepEqual(await unzipped(received), await hashesOf(root))
})

test('many picks arrive in one .zip', { skip: size > 500 * MB }, async (t) => {
  const root = mkdtempSync(join(dir, 'picked-'))
  for (let i = 0; i < 3000; i++) writeFileSync(join(root, `nota ${i}.txt`), `${i}`.repeat(i % 50))
  await newLink(...readdirSync(root).map((f) => join(root, f)))
  const { received, offered } = await download(t, 'arquivos.zip')
  assert.match(offered, /^Um \.zip com 3\.000 arquivos, /)
  assert.deepEqual(await unzipped(received), await hashesOf(root))
})

test('a file of the .zip that changes midway stops both sides, and is named only to the sender', async (t) => {
  const root = mkdtempSync(join(dir, 'picked-'))
  mkdirSync(join(root, 'fotos'))
  linkSync(file, join(root, 'fotos', 'a.bin'))
  writeFileSync(join(root, 'fotos', 'b.txt'), 'b')
  await newLink(join(root, 'fotos'))
  const { page } = await browse(t)
  await page.goto(`${site}/share#${fragment}`)
  await title(page, 'fotos.zip')
  // The app starts reading when it hears the click, and by then checked every file once.
  const started = heard('started').then(() => utimesSync(join(root, 'fotos', 'b.txt'), 1, 1))
  await page.getByRole('button', { name: 'Baixar' }).click()
  await started
  await title(page, 'O arquivo mudou no PC de quem enviou')
  const ended = await heard('ended')
  assert.equal(ended.outcome, 'file_changed')
  assert.equal(ended.changed, 'fotos/b.txt')
  assert.ok(!(await page.locator('body').innerText()).includes('b.txt'))
})

test('without access to the disk, the browser downloads it from memory', { skip: size > 500 * MB }, async (t) => {
  await newLink()
  const { page, problems } = await browse(t, { disk: false, width: 390, height: 844 })
  await page.goto(`${site}/share#${fragment}`)
  await title(page, name)
  const downloading = page.waitForEvent('download')
  await page.getByRole('button', { name: 'Baixar' }).click()
  const download = await downloading
  assert.equal(download.suggestedFilename(), name)
  assert.equal(await hashOf(await download.path()), await hashOf(file))
  assert.deepEqual(problems, [])
})

/** Lets a test speak to the page as the app, or as one that isn't ours, and end its connection. */
async function speakAsApp(context) {
  await context.addInitScript(() => {
    const create = RTCPeerConnection.prototype.createDataChannel
    RTCPeerConnection.prototype.createDataChannel = function (...args) {
      const channel = create.apply(this, args)
      window.hear = (message) => channel.onmessage({ data: JSON.stringify(message) })
      window.hearByte = () => channel.onmessage({ data: new ArrayBuffer(1) })
      window.lose = () => channel.onclose()
      return channel
    }
  })
}

test('what the app would never say does not fool the page', async (t) => {
  await newLink()
  const { page, context } = await browse(t)
  await speakAsApp(context)
  const heading = page.locator('#title')
  for (const message of [
    { type: 'stop', reason: 'done' },
    { type: 'file', name: 'outro.exe', size: 1 },
    { type: 'end', sha256: 'x' },
  ]) {
    await page.goto('about:blank')
    await page.goto(`${site}/share#${fragment}`)
    await title(page, name)
    await page.evaluate((m) => window.hear(m), message)
    assert.equal(await heading.textContent(), 'O app de quem enviou não abriu a conexão', JSON.stringify(message))
    await page.getByRole('button', { name: 'Tentar de novo' }).waitFor()
  }
})

test('a browser that cannot hold the file tells both sides', async (t) => {
  await newLink()
  const { page, context } = await browse(t, { disk: false })
  await context.addInitScript(() => {
    const parse = JSON.parse
    JSON.parse = (text) => {
      const value = parse(text)
      return value?.type === 'file' ? { ...value, size: 501 * 1024 * 1024 } : value
    }
  })
  await page.goto(`${site}/share#${fragment}`)
  await title(page, 'Este navegador não guarda um arquivo deste tamanho')
  assert.equal((await heard('ended')).outcome, 'too_large')
})

test('another link in the same tab takes the place of the first', async (t) => {
  await newLink()
  const { page } = await browse(t)
  let asked
  const waiting = new Promise((resolve) => (asked = resolve))
  await page.route('**/v2/links/**', () => asked(), { times: 1 })
  await page.clock.install()
  await page.goto(`${site}/share#${'A'.repeat(22)}.${'B'.repeat(43)}`)
  await page.clock.fastForward(3100)
  await waiting
  await page.evaluate((hash) => (location.hash = hash), fragment)
  await title(page, name)
  await page.clock.fastForward(60_000)
  assert.equal(await page.locator('#title').textContent(), name)
})

test('the sender offline is a retry away, and the page fits a phone', async (t) => {
  await newLink()
  const { page } = await browse(t, { width: 360, height: 700 })
  await page.route('**/v2/links/**', (route) => route.fulfill({ status: 409, headers: { 'Access-Control-Allow-Origin': '*' } }), { times: 1 })
  await page.goto(`${site}/share#${fragment}`)
  await title(page, 'Quem enviou está offline')
  for (const text of ['Experimental', 'veem o IP um do outro', 'precisa deixar o Shade aberto']) await page.getByText(text).first().waitFor()
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'the page scrolls sideways')
  await page.unrouteAll()
  await page.getByRole('button', { name: 'Tentar de novo' }).click()
  await title(page, name)
})

test('a wrong secret is refused and the link still works', async (t) => {
  await newLink()
  const { page } = await browse(t)
  const flipped = fragment.at(-5) === 'A' ? 'B' : 'A'
  await page.goto(`${site}/share#${fragment.slice(0, -5)}${flipped}${fragment.slice(-4)}`)
  await title(page, 'O link está incompleto')
  await page.goto('about:blank')
  await page.goto(`${site}/share#${fragment}`)
  await title(page, name)
})

/** A download caught in the middle: the disk never finishes the first write. */
async function stuck(t) {
  await newLink()
  const browser = await browse(t)
  await speakAsApp(browser.context)
  await browser.context.addInitScript(() => {
    window.showSaveFilePicker = async () => ({
      createWritable: async () => ({ write: () => new Promise((resolve) => setTimeout(resolve, 3000)), close: async () => {}, abort: async () => {} }),
    })
  })
  await browser.page.goto(`${site}/share#${fragment}`)
  await title(browser.page, name)
  await browser.page.getByRole('button', { name: 'Baixar' }).click()
  await heard('started')
  return browser
}

test('whoever downloads cancels', async (t) => {
  const { page } = await stuck(t)
  await page.getByRole('button', { name: 'Cancelar' }).click()
  await title(page, 'Download cancelado')
  assert.equal((await heard('ended')).outcome, 'refused')
})

/** The page's clock runs this much ahead of the app's, for waits of minutes. */
const later = (page, ms) => page.evaluate((ms) => { const now = performance.now.bind(performance); performance.now = () => now() + ms }, ms)

test('a download that barely moved says so on the page and offers another try', async (t) => {
  const { page, context } = await stuck(t)
  await context.grantPermissions(['clipboard-read', 'clipboard-write'])
  await page.evaluate(() => window.hear({ type: 'stop', reason: 'stalled' }))
  await title(page, 'O download quase não avançava')
  await page.getByRole('button', { name: 'Copiar detalhes' }).click()
  assert.match(await page.evaluate(() => navigator.clipboard.readText()), /Resultado: o download quase não avançava/)
  await heard('ended')
  await page.getByRole('button', { name: 'Tentar de novo' }).click()
  await title(page, name)
})

test('the page knows a download barely moved even when the app could not say it', async (t) => {
  const { page } = await stuck(t)
  await later(page, 4 * 60_000)
  await page.evaluate(() => (window.hearByte(), window.lose()))
  await title(page, 'O download quase não avançava')
})

test('a connection that falls is still called that', async (t) => {
  const { page } = await stuck(t)
  await page.evaluate(() => window.lose())
  await title(page, 'A conexão caiu')
})

test('the sender cancels', async (t) => {
  const { page } = await stuck(t)
  sender.stdin.write('\n')
  await title(page, 'Quem enviou encerrou o link')
  assert.equal((await heard('ended')).outcome, 'cancelled')
})

test('closing the page tells the sender at once', async (t) => {
  const { page } = await stuck(t)
  const closed = Date.now()
  await page.close()
  assert.equal((await heard('ended')).outcome, 'refused')
  assert.ok(Date.now() - closed < 5000)
})

test('a second page waits its turn', async (t) => {
  await stuck(t)
  const { page } = await browse(t)
  await page.goto(`${site}/share#${fragment}`)
  await title(page, 'Outra pessoa está baixando')
})

test('without a direct path both sides know in 30 seconds', async (t) => {
  await newLink()
  const { page, context } = await browse(t)
  // Neither side learns an address of the other, as when none of them answers.
  await context.addInitScript(() => {
    const without = ({ type, sdp }) => ({ type, sdp: sdp.replace(/a=candidate.*\r\n/g, '') })
    const { get } = Object.getOwnPropertyDescriptor(RTCPeerConnection.prototype, 'localDescription')
    Object.defineProperty(RTCPeerConnection.prototype, 'localDescription', { get() { return without(get.call(this)) } })
    const set = RTCPeerConnection.prototype.setRemoteDescription
    RTCPeerConnection.prototype.setRemoteDescription = function (answer) { return set.call(this, without(answer)) }
  })
  const start = Date.now()
  await page.goto(`${site}/share#${fragment}`)
  await title(page, 'Não deu para conectar direto')
  assert.equal((await heard('ended')).outcome, 'no_path')
  assert.ok(Date.now() - start < 30_000)
})

test('a link that ended says so', async (t) => {
  await newLink()
  const old = fragment
  await newLink()
  const { page } = await browse(t)
  await page.goto(`${site}/share#${old}`)
  await title(page, 'Este link não vale mais')
})

test('the report carries no name, address or link', async (t) => {
  await newLink()
  const { page, context } = await browse(t)
  await context.grantPermissions(['clipboard-read', 'clipboard-write'])
  await page.goto(`${site}/share#${fragment}`)
  await title(page, name)
  await page.getByRole('button', { name: 'Baixar' }).click()
  await title(page, 'Pronto')
  await page.getByRole('button', { name: 'Copiar detalhes' }).click()
  const text = await page.evaluate(() => navigator.clipboard.readText())
  assert.match(text, /Resultado: chegou inteiro/)
  assert.match(text, /Conexão: rede local/)
  for (const secret of [name, fragment.slice(0, 22), fragment.slice(23)]) assert.ok(!text.includes(secret))
  assert.doesNotMatch(text, /\d+\.\d+\.\d+\.\d+|[0-9a-f]+:[0-9a-f]*:[0-9a-f]+/)
})
