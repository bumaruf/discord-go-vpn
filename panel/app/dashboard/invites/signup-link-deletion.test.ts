import { describe, expect, it } from 'vitest'
import { signupLinkDeletion } from './signup-link-deletion'

describe('signupLinkDeletion', () => {
  it('names the link and says it cannot be undone', () => {
    const text = signupLinkDeletion({ label: 'Amigos', signups: 0 })
    expect(text.title).toBe('Excluir o link Amigos?')
    expect(text.description).toContain('Não dá para desfazer')
    expect(text.description).not.toContain('conta')
  })

  it('says the accounts it created keep signing in', () => {
    expect(signupLinkDeletion({ label: 'Ana', signups: 1 }).description).toContain(
      'A conta criada por ele continua entrando',
    )
    expect(signupLinkDeletion({ label: 'Amigos', signups: 3 }).description).toContain(
      'As 3 contas criadas por ele continuam entrando',
    )
  })
})
