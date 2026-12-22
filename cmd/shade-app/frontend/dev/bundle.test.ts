import { build } from 'vite'
import { beforeAll, expect, it, vi } from 'vitest'
import { me } from './samples'

let files: { name: string; text: string; modules: string[] }[]

beforeAll(async () => {
  vi.stubEnv('NODE_ENV', 'production')
  const built = await build({
    root: decodeURI(new URL('..', import.meta.url).pathname),
    build: { write: false },
    logLevel: 'silent',
  })
  vi.unstubAllEnvs()
  if (!('output' in built)) throw new Error('expected a single build')
  files = built.output.map((f) =>
    f.type === 'chunk'
      ? { name: f.fileName, text: f.code, modules: Object.keys(f.modules) }
      : { name: f.fileName, text: typeof f.source === 'string' ? f.source : '', modules: [] },
  )
}, 60_000)

it('ships the app', () => {
  expect(files.flatMap((f) => f.modules).some((m) => m.endsWith('/src/App.tsx'))).toBe(true)
  expect(files.some((f) => f.text.includes('main.service.'))).toBe(true)
})

it('ships what turns the browser off', () => {
  expect(files.flatMap((f) => f.modules).some((m) => m.endsWith('/src/browser.ts'))).toBe(true)
})

it('ships nothing of the boards: no module, page, sample or class', () => {
  expect(files.flatMap((f) => f.modules).filter((m) => m.includes('/frontend/dev/'))).toEqual([])
  expect(files.filter((f) => f.name.endsWith('.html')).map((f) => f.name)).toEqual(['index.html'])
  for (const f of files) {
    expect(f.text, f.name).not.toContain(me.email)
    expect(f.text, f.name).not.toContain('--board:')
  }
})
