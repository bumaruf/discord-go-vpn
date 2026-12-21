import type { Board, Boards } from './board'

const files = import.meta.glob<Boards>('./boards/*.tsx', { eager: true, import: 'default' })

/** Every board by its address, "<file>/<name>": a new file in boards/ is enough. */
export const boards: Record<string, Board> = Object.fromEntries(
  Object.entries(files).flatMap(([path, inFile]) => {
    const file = path.replace('./boards/', '').replace('.tsx', '')
    return Object.entries(inFile).map(([name, board]) => [`${file}/${name}`, board])
  }),
)
