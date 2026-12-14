import { afterEach, describe, expect, it, vi } from 'vitest'

vi.mock('./visitor', () => ({
  visitorHeaders: async () => ({ 'X-Visitor-Addr': '203.0.113.9', 'X-Visitor-Signature': 'sig' }),
}))
vi.mock('./provisiond-url', () => ({ provisiondUrl: (path: string) => `https://vpn.test${path}` }))

import { readLoginLink, readSignupLink } from './account-api'

afterEach(() => vi.unstubAllGlobals())

describe('account API calls', () => {
  it.each([
    ['a login link', () => readLoginLink('token')],
    ['a signup link', () => readSignupLink('code')],
  ])('name the visitor when reading %s', async (_, read) => {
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
