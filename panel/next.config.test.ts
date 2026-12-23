import {
  getRedirectUrl,
  unstable_getResponseFromNextConfig,
} from 'next/experimental/testing/server'
import { describe, expect, it } from 'vitest'
import nextConfig from './next.config'

describe('v1 area redirects', () => {
  it.each([
    ['/dashboard/v1', '/dashboard/invites'],
    ['/dashboard/v1/devices', '/dashboard/peers'],
    ['/dashboard/v1/devices?device=d1&period=7d', '/dashboard/peers?device=d1&period=7d'],
    ['/dashboard/v1/anything/else', '/dashboard'],
    ['/dashboard/peers', null],
  ])('sends %s to %s', async (from, to) => {
    const origin = 'https://panel.example.com'
    const response = await unstable_getResponseFromNextConfig({ url: origin + from, nextConfig })
    expect(getRedirectUrl(response)).toBe(to && origin + to)
  })
})
