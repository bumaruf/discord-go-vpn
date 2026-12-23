import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import * as share from './public/share-link.js'

const fixture = (name) => JSON.parse(readFileSync(new URL(`../testdata/contracts/${name}`, import.meta.url)))

const messages = fixture('share-link-messages.json')

const MB = 1024 * 1024

test('signs as the app does', async () => {
  const c = fixture('share-link-mac.json')
  assert.equal(await share.offerMAC(c.secret, c.offer), c.offer_mac)
  assert.equal(await share.answerMAC(c.secret, c.offer, c.answer), c.answer_mac)
})

test('reads only a whole link', () => {
  const [id, secret] = ['q8Jm0bq1yXv3sQ0mXc2R7w', fixture('share-link-mac.json').secret]
  assert.deepEqual(share.readLink(`#${id}.${secret}`), { id, secret })
  for (const hash of ['', '#', `#${id}`, `#${id}.${secret.slice(1)}`, `#${id}.${secret}x`, `#${id}/${secret}`])
    assert.equal(share.readLink(hash), null, hash)
})

test('only the public site talks to the production server', () => {
  assert.equal(share.serverFor('shade.bumaruf.dev'), 'https://vpn-api.bumaruf.dev')
  for (const host of ['shade-site-pr-9.bumaruf.workers.dev', 'localhost', 'shade.bumaruf.dev.example.com'])
    assert.equal(share.serverFor(host), 'https://vpn-api-preview.bumaruf.dev', host)
})

/** A sink that writes when told to. */
function slowSink() {
  const writes = []
  const calls = []
  return {
    writes,
    calls,
    sink: {
      write: (blob) => new Promise((resolve, reject) => writes.push({ size: blob.size, resolve, reject })),
      close: async () => void calls.push('close'),
      abort: async () => void calls.push('abort'),
    },
  }
}

const settled = () => new Promise((resolve) => setTimeout(resolve))

test('acknowledges only what is written, in blocks', async () => {
  const { sink, writes, calls } = slowSink()
  const said = []
  const d = new share.Download({ size: 9 * MB, sink, tell: (m) => said.push(m) })
  for (let i = 0; i < 9; i++) d.chunk(new ArrayBuffer(MB))
  assert.deepEqual(writes.map((w) => w.size), [4 * MB])
  assert.deepEqual(said, [])
  writes[0].resolve()
  await settled()
  assert.deepEqual(said, [{ ...messages.ack, bytes: 4 * MB }])
  d.end()
  for (const i of [1, 2]) {
    writes[i].resolve()
    await settled()
  }
  assert.equal(await d.finished, 'done')
  assert.deepEqual(writes.map((w) => w.size), [4 * MB, 4 * MB, MB])
  assert.deepEqual(said.slice(1), [{ ...messages.ack, bytes: 8 * MB }, { ...messages.ack, bytes: 9 * MB }, messages.done])
  assert.deepEqual(calls, ['close'])
})

test('an empty file is done at once', async () => {
  const { sink } = slowSink()
  const said = []
  const d = new share.Download({ size: 0, sink, tell: (m) => said.push(m) })
  d.end()
  assert.equal(await d.finished, 'done')
  assert.deepEqual(said, [messages.done])
})

test('a file of another size is thrown away', async () => {
  for (const got of [99, 101]) {
    const { sink, writes, calls } = slowSink()
    const d = new share.Download({ size: 100, sink, tell: () => {} })
    d.chunk(new ArrayBuffer(got))
    d.end()
    writes[0]?.resolve()
    assert.equal(await d.finished, 'broken')
    assert.deepEqual(calls, ['abort'])
  }
})

test('an app that sends more than was written is cut off', async () => {
  const { sink, writes } = slowSink()
  const d = new share.Download({ size: 1000 * MB, sink, tell: () => {} })
  for (let i = 0; i < 10; i++) d.chunk(new ArrayBuffer(5 * MB))
  writes[0].resolve()
  assert.equal(await d.finished, 'broken')
})

test('tells a connection that fell from a file that had barely been coming', () => {
  const minute = 60_000
  const after = (rate, minutes, silence = 0) => {
    const arrival = new share.Arrival(0)
    let received = 0
    for (let at = 1000; at <= minutes * minute; at += 1000) arrival.note((received += rate), at)
    return arrival.barelyMoved(received, (minutes + silence) * minute)
  }
  assert.equal(after(1024, 4), true)
  assert.equal(after(1024, 1), false, 'too early to say')
  assert.equal(after(8 * 1024, 4), false)
  assert.equal(after(MB, 60, 0.25), false)
  assert.equal(after(MB, 60, 3), false, 'a PC that slept')
})

test('a name can’t hide its real ending', () => {
  const read = (name) => share.readMessage(JSON.stringify({ type: 'file', name, size: 1 })).name
  assert.equal(read('fatura\u202efdp.exe'), 'faturafdp.exe')
  assert.equal(read('foto 👨‍👩‍👧.png'), 'foto 👨‍👩‍👧.png')
  assert.equal(read('\u202e'), 'arquivo')
})

test('a full disk stops the download', async () => {
  const { sink, writes, calls } = slowSink()
  const d = new share.Download({ size: 5 * MB, sink, tell: () => {} })
  d.chunk(new ArrayBuffer(5 * MB))
  writes[0].reject(new Error('QuotaExceededError'))
  assert.equal(await d.finished, 'disk')
  assert.deepEqual(calls, ['abort'])
})

test('cancelling waits for the write under way and never says done', async () => {
  const { sink, writes, calls } = slowSink()
  const said = []
  const d = new share.Download({ size: 5 * MB, sink, tell: (m) => said.push(m) })
  d.chunk(new ArrayBuffer(5 * MB))
  d.end()
  d.stop('cancelled')
  assert.deepEqual(calls, [])
  writes[0].resolve()
  assert.equal(await d.finished, 'cancelled')
  assert.deepEqual(calls, ['abort'])
  assert.deepEqual(said, [])
})

test('a cancel while the file is put in its place is too late', async () => {
  let closed
  const sink = { write: async () => {}, close: () => new Promise((resolve) => (closed = resolve)), abort: async () => {} }
  const d = new share.Download({ size: 1, sink, tell: () => {} })
  d.chunk(new ArrayBuffer(1))
  d.end()
  await settled()
  assert.equal(d.closing, true)
  closed()
  assert.equal(await d.finished, 'done')
  assert.equal(d.closing, false)
})

test('a download given up leaves no empty file', async () => {
  for (const [size, removed] of [[0, 1], [7, 0]]) {
    let removals = 0
    const handle = {
      createWritable: async () => ({ abort: async () => {} }),
      getFile: async () => ({ size }),
      remove: async () => void removals++,
    }
    await (await share.diskSink(handle)).abort()
    assert.equal(removals, removed)
  }
})

test('speaks the messages of the contract', () => {
  assert.deepEqual(share.say.start(messages.start.browser), messages.start)
  assert.deepEqual(share.say.ack(messages.ack.bytes), messages.ack)
  assert.deepEqual(share.say.stop('too_large', messages.page_stop.browser), messages.page_stop)
  for (const m of [messages.file, messages.zip, messages.end, messages.stop, messages.stalled]) assert.deepEqual(share.readMessage(JSON.stringify(m)), m)
})

test('refuses what the app would never say', () => {
  for (const m of [
    null, [], 'x', { type: 'toString' }, { type: 'file', name: 'a' }, { type: 'file', name: 'a', size: 'x' },
    { type: 'file', name: 'a', size: -1 }, { type: 'file', name: '', size: 1 }, { type: 'file', name: 'a', size: 1, files: 0 },
    { type: 'file', name: 'a', size: 1, files: '<b>' }, { type: 'stop', reason: 'done' },
    { type: 'end', sha256: 'x\ny' },
  ])
    assert.equal(share.readMessage(JSON.stringify(m)), null, JSON.stringify(m))
  assert.equal(share.readMessage('{'), null)
})

test('says what is in a .zip', () => {
  assert.equal(share.contentText({ size: 100 * MB }), '100 MB')
  assert.equal(share.contentText({ size: 100 * MB, files: 1 }), 'Um .zip com 1 arquivo, 100 MB')
  assert.equal(share.contentText({ size: 100 * MB, files: 1312 }), 'Um .zip com 1.312 arquivos, 100 MB')
  assert.match(share.report({ outcome: 'x', size: 1, files: 312, browser: '' }), /Conteúdo: \.zip com 312 arquivos/)
})

test('names the browser', () => {
  const chrome = 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Safari/537.36'
  assert.equal(share.browserName(chrome), 'Chrome 143, Windows')
  assert.equal(share.browserName(`${chrome} Edg/143.0.0.0`), 'Edge 143, Windows')
  assert.equal(share.browserName('Mozilla/5.0 (X11; Linux x86_64; rv:146.0) Gecko/20100101 Firefox/146.0'), 'Firefox 146, Linux')
  const iphone = 'Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1'
  assert.equal(share.browserName(iphone), 'Safari 18, iOS')
  assert.equal(share.browserName('curl'), 'Outro navegador, outro sistema')
})

test('the report says how it went and nothing of who', () => {
  const text = share.report({
    outcome: 'chegou inteiro', size: 100 * MB, received: 100 * MB, seconds: 4,
    connection: 'internet_ipv4', browser: 'Chrome 143, Windows', publicAddress: true, name: 'segredo.pdf',
  })
  assert.equal(
    text,
    'Shade, envio por link (experimental), quem baixa\nResultado: chegou inteiro\nTamanho: 100 MB\n' +
      'Velocidade média: 25,0 MB/s\nConexão: internet, IPv4\nEndereço público: encontrado\nNavegador: Chrome 143, Windows',
  )
})
