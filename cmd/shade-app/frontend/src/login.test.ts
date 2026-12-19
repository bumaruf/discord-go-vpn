import { describe, expect, it } from 'vitest'
import { codeBoxes, codeLabel, countdownText, serverLabel } from './login'

describe('codeBoxes', () => {
  it('puts each digit of the code in its own box', () => {
    expect(codeBoxes('4821')).toEqual(['4', '8', '2', '1'])
  })

  it('ignores spaces around and inside the code', () => {
    expect(codeBoxes(' 48 21 ')).toEqual(['4', '8', '2', '1'])
  })
})

describe('codeLabel', () => {
  it('reads the whole code digit by digit', () => {
    expect(codeLabel('4821')).toBe('Código 4 8 2 1')
  })
})

describe('serverLabel', () => {
  it('shows the server typed or saved', () => {
    expect(serverLabel('vpn.exemplo.com', 'vpn-api.bumaruf.dev')).toBe('vpn.exemplo.com')
  })

  it('falls back to the default server when none is set', () => {
    expect(serverLabel('', 'vpn-api.bumaruf.dev')).toBe('vpn-api.bumaruf.dev')
    expect(serverLabel('   ', 'vpn-api.bumaruf.dev')).toBe('vpn-api.bumaruf.dev')
  })

  it('drops the https:// scheme and the trailing slash of a URL', () => {
    expect(serverLabel('https://vpn-api.bumaruf.dev/', 'x')).toBe('vpn-api.bumaruf.dev')
    expect(serverLabel('https://vpn.exemplo.com:8443', 'x')).toBe('vpn.exemplo.com:8443')
  })

  it('keeps a scheme other than https, which is worth noticing', () => {
    expect(serverLabel('http://10.0.0.1:8080', 'x')).toBe('http://10.0.0.1:8080')
  })
})

describe('countdownText', () => {
  const expires = '2026-12-18T12:10:00Z'
  const at = (iso: string) => Date.parse(iso)

  it('counts down in minutes and seconds', () => {
    expect(countdownText(expires, at('2026-12-18T12:00:19Z'))).toBe('Esperando a confirmação · expira em 9:41')
    expect(countdownText(expires, at('2026-12-18T12:09:55Z'))).toBe('Esperando a confirmação · expira em 0:05')
  })

  it('rounds partial seconds down', () => {
    expect(countdownText(expires, at('2026-12-18T12:09:58.500Z'))).toBe('Esperando a confirmação · expira em 0:01')
  })

  it('says the request expired once the time is up', () => {
    expect(countdownText(expires, at('2026-12-18T12:10:00Z'))).toBe('O pedido expirou: peça um novo.')
    expect(countdownText(expires, at('2026-12-18T12:30:00Z'))).toBe('O pedido expirou: peça um novo.')
  })
})
