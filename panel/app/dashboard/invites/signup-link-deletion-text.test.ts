import { describe, expect, it } from 'vitest'
import { signupLinkDeletionText } from './signup-link-deletion-text'

describe('signupLinkDeletionText', () => {
  it('names the link and says it cannot be undone', () => {
    const text = signupLinkDeletionText({ label: 'Amigos', signups: 0 })
    expect(text.title).toBe('Excluir o link Amigos?')
    expect(text.description).toContain('Não dá para desfazer')
    expect(text.description).not.toContain('conta')
  })

  it('says the accounts it created are not affected', () => {
    expect(signupLinkDeletionText({ label: 'Ana', signups: 1 }).description).toContain(
      'A conta criada por ele não é afetada',
    )
    expect(signupLinkDeletionText({ label: 'Amigos', signups: 3 }).description).toContain(
      'As 3 contas criadas por ele não são afetadas',
    )
  })
})
