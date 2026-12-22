export function accessKeyDeletionText({ label, signups }: { label: string; signups: number }) {
  const accounts =
    signups === 0
      ? ''
      : signups === 1
        ? ' A conta criada com ela não é afetada.'
        : ` As ${signups} contas criadas com ela não são afetadas.`
  return {
    title: `Excluir a chave ${label}?`,
    description: `A chave para de criar contas e some desta lista.${accounts} Não dá para desfazer.`,
  }
}

/** What the admin sends with a key: the app finds the key inside it when it is pasted whole. */
export function accessKeyMessage(key: string): string {
  return `Você foi convidado para o Shade: o Discord por um túnel só dele e salas privadas para jogar com os amigos.

1. Baixe e instale: https://shade.bumaruf.dev
2. Abra o Shade e digite o seu e-mail.
3. Cole esta chave de acesso:

${key}`
}
