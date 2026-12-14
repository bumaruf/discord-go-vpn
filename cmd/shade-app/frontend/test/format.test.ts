import assert from 'node:assert/strict'
import { test } from 'node:test'
import { cleanCode, codeFrom } from '../src/format.ts'

test('a typed code keeps its letters and digits', () => {
  assert.equal(codeFrom('k7q-4mx'), 'K7Q4MX')
})

test('a pasted room link gives its code, not the letters of the link', () => {
  assert.equal(codeFrom('https://vpn.bumaruf.dev/s/K7Q4MX'), 'K7Q4MX')
  assert.equal(codeFrom('https://vpn.bumaruf.dev/s/k7q-4mx?server=x'), 'K7Q4MX')
  assert.equal(codeFrom('  shade://room/K7Q4MX  '), 'K7Q4MX')
  assert.equal(codeFrom('govpn://room/K7Q-4MX?server=https%3A%2F%2Fx'), 'K7Q4MX')
  assert.equal(codeFrom('Entra na minha sala "Sexta": https://vpn.bumaruf.dev/s/K7Q4MX'), 'K7Q4MX')
})

test('cleanCode still drops everything else', () => {
  assert.equal(cleanCode('a-b c'), 'ABC')
})
