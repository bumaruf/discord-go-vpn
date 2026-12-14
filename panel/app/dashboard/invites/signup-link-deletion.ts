import type { SignupLinkRow } from './signup-link-list'

export function signupLinkDeletion({ label, signups }: Pick<SignupLinkRow, 'label' | 'signups'>) {
  const accounts =
    signups === 0
      ? ''
      : signups === 1
        ? ' A conta criada por ele continua entrando.'
        : ` As ${signups} contas criadas por ele continuam entrando.`
  return {
    title: `Excluir o link ${label}?`,
    description: `O link para de aceitar cadastros e some desta lista.${accounts} Não dá para desfazer.`,
  }
}
