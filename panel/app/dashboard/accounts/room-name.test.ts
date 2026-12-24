import { expect, it } from 'vitest'
import { roomName } from './room-name'

// The cases of internal/roomname/roomname_test.go, which holds the rule.
it.each([
  ['Otávio', 'otavio.shade'],
  ['Bia Souza', 'bia-souza.shade'],
  [' João_Pé ', 'joao-pe.shade'],
  ['x--y', 'x-y.shade'],
  ['-42-', '42.shade'],
  ['Rafa 🎮', 'rafa.shade'],
  ['!!', null],
  ['日本', null],
  ['a\u0301gua', 'agua.shade'],
])('names %s in the rooms', (nickname, name) => {
  expect(roomName(nickname)).toBe(name)
})
