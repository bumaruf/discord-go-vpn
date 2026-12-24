import { afterEach, describe, expect, it, vi } from 'vitest'

vi.mock('./visitor', () => ({
  visitorHeaders: async () => ({ 'X-Visitor-Addr': '203.0.113.9', 'X-Visitor-Signature': 'sig' }),
}))
vi.mock('./provisiond-url', () => ({ provisiondUrl: (path: string) => `https://vpn.test${path}` }))

import { enterLoginCode, startLogin } from './account-api'

afterEach(() => vi.unstubAllGlobals())

describe('account API calls', () => {
  it.each([
    ['a login', () => startLogin({ email: 'bia@exemplo.com', device_name: 'pc' })],
    ['a typed code', () => enterLoginCode({ request_id: 'r', poll_secret: 's', code: '482913' })],
  ])('name the visitor when sending %s', async (_, read) => {
    const fetchMock = vi.fn<typeof fetch>(async () => Response.json({}))
    vi.stubGlobal('fetch', fetchMock)
    await read()
    const init = fetchMock.mock.calls[0][1]
    expect(init?.headers).toMatchObject({
      'X-Visitor-Addr': '203.0.113.9',
      'X-Visitor-Signature': 'sig',
    })
  })
})
