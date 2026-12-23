import { afterEach, describe, expect, it, vi } from 'vitest'
import { roomAppLink } from './room-app-link'

afterEach(() => vi.unstubAllEnvs())

describe('roomAppLink', () => {
  it('carries the server the panel talks to', () => {
    vi.stubEnv('PROVISIOND_URL', 'https://vpn-api.example.com/')
    expect(roomAppLink('K7Q-4MX')).toBe('shade://room/K7Q-4MX?server=vpn-api.example.com')
  })

  it('leaves the server out when the panel has none', () => {
    vi.stubEnv('PROVISIOND_URL', '')
    expect(roomAppLink('K7Q-4MX')).toBe('shade://room/K7Q-4MX')
  })
})
