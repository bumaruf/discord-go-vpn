import { afterEach, describe, expect, it, vi } from 'vitest'
import { appLink } from './app-links'

afterEach(() => vi.unstubAllEnvs())

describe('appLink', () => {
  it('carries the server the panel talks to', () => {
    vi.stubEnv('PROVISIOND_URL', 'https://vpn-api.example.com/')
    expect(appLink('invite', 'k7qm4xa2pz')).toBe(
      'govpn://invite/k7qm4xa2pz?server=vpn-api.example.com',
    )
    expect(appLink('room', 'K7Q-4MX')).toBe('govpn://room/K7Q-4MX?server=vpn-api.example.com')
  })

  it('leaves the server out when the panel has none', () => {
    vi.stubEnv('PROVISIOND_URL', '')
    expect(appLink('invite', 'abc')).toBe('govpn://invite/abc')
  })
})
