export function signupLinkDeletionText({ label, signups }: { label: string; signups: number }) {
  const accounts =
    signups === 0
      ? ''
      : signups === 1
        ? ' A conta criada por ele não é afetada.'
        : ` As ${signups} contas criadas por ele não são afetadas.`
  return {
    title: `Excluir o link ${label}?`,
    description: `O link para de aceitar cadastros e some desta lista.${accounts} Não dá para desfazer.`,
  }
}
