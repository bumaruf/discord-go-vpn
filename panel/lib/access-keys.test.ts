import { expect, it, vi } from 'vitest'
import invitesFixture from '../../testdata/contracts/panel-invites.json'
import { accessKeys } from './access-keys'
import { listRecentInvites } from './invites'
import { readProvisiond } from './provisiond'

vi.mock('./provisiond', () => ({ readProvisiond: vi.fn() }))

it('leaves the v1 tokens out of the access keys', async () => {
  vi.mocked(readProvisiond).mockResolvedValue(invitesFixture)

  const labels = accessKeys(await listRecentInvites()).map((key) => key.label)
  expect(labels).toEqual(['Galera do Valheim'])
})
