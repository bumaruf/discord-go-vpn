import { afterEach, describe, expect, it, vi } from 'vitest'
import fixture from '../../testdata/contracts/visitor-signature.json'

const requestHeaders = vi.hoisted(() => ({ value: new Headers() }))
vi.mock('next/headers', () => ({ headers: async () => requestHeaders.value }))
vi.mock('@opennextjs/cloudflare', () => ({ getCloudflareContext: vi.fn() }))

import { visitorHeaders, visitorSignature } from './visitor'

afterEach(() => {
  vi.unstubAllEnvs()
  requestHeaders.value = new Headers()
})

describe('visitorSignature', () => {
  it('matches provisiond (testdata/contracts/visitor-signature.json)', () => {
    expect(visitorSignature(fixture.secret, fixture.addr)).toBe(fixture.signature)
  })
})

describe('visitorHeaders', () => {
  it('names the visitor Cloudflare saw, signed with the panel secret', async () => {
    vi.stubEnv('VPN_PANEL_SECRET', fixture.secret)
    requestHeaders.value = new Headers({ 'cf-connecting-ip': fixture.addr })
    expect(await visitorHeaders()).toEqual({
      'X-Visitor-Addr': fixture.addr,
      'X-Visitor-Signature': fixture.signature,
    })
  })

  it('sends nothing without the secret or an address', async () => {
    requestHeaders.value = new Headers({ 'cf-connecting-ip': fixture.addr })
    expect(await visitorHeaders()).toEqual({})
    vi.stubEnv('VPN_PANEL_SECRET', fixture.secret)
    requestHeaders.value = new Headers()
    expect(await visitorHeaders()).toEqual({})
  })
})
