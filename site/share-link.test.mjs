import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import * as share from './public/share-link.js'

const fixture = (name) => JSON.parse(readFileSync(new URL(`../testdata/contracts/${name}`, import.meta.url)))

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
  const d = new share.Download({ size: 9 * MB, sink, say: (m) => said.push(m) })
  for (let i = 0; i < 9; i++) d.chunk(new ArrayBuffer(MB))
  assert.deepEqual(writes.map((w) => w.size), [4 * MB])
  assert.deepEqual(said, [])
  writes[0].resolve()
  await settled()
  assert.deepEqual(said, [{ type: 'ack', bytes: 4 * MB }])
  d.end()
  writes[1].resolve()
  await settled()
  assert.equal(await d.finished, 'done')
  assert.deepEqual(said.slice(1), [{ type: 'ack', bytes: 9 * MB }, { type: 'done' }])
  assert.deepEqual(calls, ['close'])
})

test('an empty file is done at once', async () => {
  const { sink } = slowSink()
  const said = []
  const d = new share.Download({ size: 0, sink, say: (m) => said.push(m) })
  d.end()
  assert.equal(await d.finished, 'done')
  assert.deepEqual(said, [{ type: 'done' }])
})

test('a file of another size is thrown away', async () => {
  for (const got of [99, 101]) {
    const { sink, writes, calls } = slowSink()
    const d = new share.Download({ size: 100, sink, say: () => {} })
    d.chunk(new ArrayBuffer(got))
    d.end()
    writes[0]?.resolve()
    assert.equal(await d.finished, 'broken')
    assert.deepEqual(calls, ['abort'])
  }
})

test('a full disk stops the download', async () => {
  const { sink, writes, calls } = slowSink()
  const d = new share.Download({ size: 5 * MB, sink, say: () => {} })
  d.chunk(new ArrayBuffer(5 * MB))
  writes[0].reject(new Error('QuotaExceededError'))
  assert.equal(await d.finished, 'disk')
  assert.deepEqual(calls, ['abort'])
})

test('cancelling waits for the write under way and never says done', async () => {
  const { sink, writes, calls } = slowSink()
  const said = []
  const d = new share.Download({ size: 5 * MB, sink, say: (m) => said.push(m) })
  d.chunk(new ArrayBuffer(5 * MB))
  d.end()
  d.stop('cancelled')
  assert.deepEqual(calls, [])
  writes[0].resolve()
  assert.equal(await d.finished, 'cancelled')
  assert.deepEqual(calls, ['abort'])
  assert.deepEqual(said, [])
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
