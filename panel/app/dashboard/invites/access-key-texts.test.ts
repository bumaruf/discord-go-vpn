import { describe, expect, it } from 'vitest'
import { TAGLINE } from '@/lib/product'
import { accessKeyDeletionText, accessKeyMessage } from './access-key-texts'

describe('accessKeyDeletionText', () => {
  it('names the key and says it cannot be undone', () => {
    const text = accessKeyDeletionText({ label: 'Amigos', signups: 0 })
    expect(text.title).toBe('Excluir a chave Amigos?')
    expect(text.description).toContain('Não dá para desfazer')
    expect(text.description).not.toContain('conta ')
  })

  it('says the accounts it created are not affected', () => {
    expect(accessKeyDeletionText({ label: 'Ana', signups: 1 }).description).toContain(
      'A conta criada com ela não é afetada',
    )
    expect(accessKeyDeletionText({ label: 'Amigos', signups: 3 }).description).toContain(
      'As 3 contas criadas com ela não são afetadas',
    )
  })
})

describe('accessKeyMessage', () => {
  it('says what Shade is, where to download it, and ends in the key', () => {
    const message = accessKeyMessage('SHADE-RE5T-SMNJ-H8QB')
    expect(message).toContain(TAGLINE)
    expect(message).toContain('https://shade.bumaruf.dev')
    expect(message).toMatch(/\nSHADE-RE5T-SMNJ-H8QB$/)
  })
})
