import { describe, expect, it } from 'vitest'
import { deviceActionTexts } from './device-action-texts'

describe('deviceActionTexts', () => {
  it("speaks of the account, the rooms and the account's page for an account's device", () => {
    const texts = deviceActionTexts({ accountId: 'acc1' })
    expect(texts.block).toContain('salas')
    expect(texts.drops).toContain('salas')
    expect(texts.block).toContain('conta')
    expect(texts.cutOff).toMatchObject({
      title: 'Suspender a conta',
      href: '/dashboard/accounts',
    })
  })

  it('speaks of the connection alone, with no account to suspend, for a device without one', () => {
    const texts = deviceActionTexts({})
    expect(texts.block).not.toContain('conta')
    expect(texts.drops).not.toContain('salas')
    expect(texts.cutOff).toBeNull()
  })
})
