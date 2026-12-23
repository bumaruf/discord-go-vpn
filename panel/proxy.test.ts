import {
  getRedirectUrl,
  unstable_doesMiddlewareMatch,
  unstable_getResponseFromNextConfig,
} from 'next/experimental/testing/server'
import { describe, expect, it, vi } from 'vitest'
import nextConfig from './next.config'
import { config } from './proxy'

// next-auth imports `next/server`, which doesn't resolve outside Next; only the matcher is under test.
vi.mock('next-auth', () => ({ default: () => ({ auth: vi.fn() }) }))

describe('proxy matcher', () => {
  it.each([
    ['/dashboard', true],
    ['/dashboard/peers', true],
    ['/dashboard/invites', true],
    ['/login', false],
    ['/api/live', false],
  ])('runs on %s: %s', (url, matches) => {
    expect(unstable_doesMiddlewareMatch({ config, nextConfig, url })).toBe(matches)
  })
})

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
