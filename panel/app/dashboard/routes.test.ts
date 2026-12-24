import { describe, expect, it } from 'vitest'
import { accountHref, isRouteActive } from './routes'

describe('isRouteActive', () => {
  it('marks the overview only on its exact path', () => {
    expect(isRouteActive('/dashboard', '/dashboard')).toBe(true)
    expect(isRouteActive('/dashboard', '/dashboard/accounts')).toBe(false)
  })

  it('marks another page on its path and below', () => {
    expect(isRouteActive('/dashboard/accounts', '/dashboard/accounts')).toBe(true)
    expect(isRouteActive('/dashboard/accounts', '/dashboard/accounts/detail')).toBe(true)
    expect(isRouteActive('/dashboard/accounts', '/dashboard/invites')).toBe(false)
  })
})

describe('accountHref', () => {
  it('links an account, and a device open over it', () => {
    expect(accountHref('a1')).toBe('/dashboard/accounts/a1')
    expect(accountHref('a1', 'd/2')).toBe('/dashboard/accounts/a1?device=d%2F2')
  })
})
