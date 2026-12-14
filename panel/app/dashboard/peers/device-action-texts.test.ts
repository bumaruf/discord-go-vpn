import { describe, expect, it } from 'vitest'
import { deviceActionTexts } from './device-action-texts'

describe('deviceActionTexts', () => {
  it("speaks of the account, the rooms and the account's page for an account's device", () => {
    for (const device of [{ accountId: 'acc1' }, { accountId: 'acc1', inviteId: 'inv1' }]) {
      const texts = deviceActionTexts(device)
      expect(texts.block).toContain('salas')
      expect(texts.drops).toContain('salas')
      expect(texts.block).toContain('conta')
      expect(texts.block).not.toContain('convite')
      expect(texts.cutOff).toMatchObject({
        title: 'Suspender a conta',
        href: '/dashboard/accounts',
      })
    }
  })

  it('keeps the invite for a device that leases with a v1 token', () => {
    const texts = deviceActionTexts({ inviteId: 'inv1' })
    expect(texts.block).toContain('convite')
    expect(texts.block).not.toContain('salas')
    expect(texts.drops).not.toContain('salas')
    expect(texts.cutOff).toMatchObject({ title: 'Revogar o convite', href: '/dashboard/invites' })
  })

  it('offers no way to cut off a device with neither', () => {
    expect(deviceActionTexts({}).cutOff).toBeNull()
  })
})
