const UNACCENTED = new Map(
  ['aáàâãä', 'eéèêë', 'iíìîï', 'oóòôõö', 'uúùûü', 'cç', 'nñ'].flatMap(([base, ...accented]) =>
    accented.map((letter) => [letter, base] as const),
  ),
)

/** A nickname's DNS name in the rooms, by the rule of internal/roomname; `null` when it has none. */
export function roomName(nickname: string): string | null {
  const label = nickname
    .toLowerCase()
    .replace(/[^a-z0-9 \-_.]/gu, (letter) => UNACCENTED.get(letter) ?? '')
    .replace(/[ \-_.]+/g, '-')
    .replace(/^-|-$/g, '')
  return label ? `${label}.shade` : null
}
