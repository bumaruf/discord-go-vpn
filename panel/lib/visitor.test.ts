import { afterEach, describe, expect, it, vi } from 'vitest'
import fixture from '../../testdata/contracts/visitor-signature.json'

const requestHeaders = vi.hoisted(() => ({ value: new Headers() }))
vi.mock('next/headers', () => ({ headers: async () => requestHeaders.value }))

import {
  VISITOR_ADDR_HEADER,
  VISITOR_SIGNATURE_HEADER,
  visitorHeaders,
  visitorSignature,
} from './visitor'

afterEach(() => {
  vi.unstubAllEnvs()
  vi.useRealTimers()
  requestHeaders.value = new Headers()
})

describe('visitorSignature', () => {
  it('matches provisiond (testdata/contracts/visitor-signature.json)', () => {
    expect(visitorSignature(fixture.secret, fixture.addr, fixture.exp)).toBe(fixture.signature)
    expect(VISITOR_ADDR_HEADER).toBe(fixture.addr_header)
    expect(VISITOR_SIGNATURE_HEADER).toBe(fixture.signature_header)
  })
})

describe('visitorHeaders', () => {
  it('names the visitor Cloudflare saw, signed for a minute', async () => {
    vi.useFakeTimers()
    vi.setSystemTime((fixture.exp - 60) * 1000)
    vi.stubEnv('VPN_PANEL_SECRET', fixture.secret)
    requestHeaders.value = new Headers({ 'cf-connecting-ip': fixture.addr })
    expect(await visitorHeaders()).toEqual({
      [fixture.addr_header]: fixture.addr,
      [fixture.signature_header]: fixture.signature,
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
