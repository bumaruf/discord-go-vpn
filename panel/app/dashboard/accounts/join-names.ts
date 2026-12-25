const list = new Intl.ListFormat('pt-BR', { type: 'conjunction' })

/** "Valheim, CS e Minecraft" */
export function joinNames(names: string[]): string {
  return list.format(names)
}
