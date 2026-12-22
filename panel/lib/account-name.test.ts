import { expect, it } from 'vitest'

import { accountName } from './account-name'

it('calls an account by its email until it has a nickname', () => {
  expect(accountName({ nickname: 'bia', email: 'bia@exemplo.com' })).toBe('bia')
  expect(accountName({ nickname: '', email: 'nova@exemplo.com' })).toBe('nova@exemplo.com')
})
