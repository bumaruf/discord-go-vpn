import { describe, expect, it } from 'vitest'
import { codeBoxes, codeLabel, countdownText, loginLink, loginQRCountdown, needsNewLoginQR, serverLabel } from './login'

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

describe('loginLink', () => {
  const code = 'bG9naW4tcXItY29kZS10aGF0LWlzLTMyLWJ5dGVzLWxvbmc'

  it('carries the account server without https:// and the code', () => {
    expect(loginLink('https://vpn-api.bumaruf.dev', code)).toBe(`shade://login?server=vpn-api.bumaruf.dev&code=${code}`)
  })

  it('keeps a port, and a scheme other than https, escaped', () => {
    expect(loginLink('https://vpn.exemplo.com:8443', 'c0de')).toBe(
      'shade://login?server=vpn.exemplo.com%3A8443&code=c0de',
    )
    expect(loginLink('http://10.0.0.1:8080', 'c0de')).toBe(
      'shade://login?server=http%3A%2F%2F10.0.0.1%3A8080&code=c0de',
    )
  })
})

describe('loginQRCountdown', () => {
  const expires = '2026-12-18T18:02:00Z'
  const at = (iso: string) => Date.parse(iso)

  it('says how long the QR still holds', () => {
    expect(loginQRCountdown(expires, at('2026-12-18T18:00:00Z'))).toBe('Vale por mais 2:00')
    expect(loginQRCountdown(expires, at('2026-12-18T18:01:51.400Z'))).toBe('Vale por mais 0:08')
  })

  it('says a new one is on its way once it expired', () => {
    expect(loginQRCountdown(expires, at('2026-12-18T18:02:00Z'))).toBe('Gerando outro QR…')
    expect(loginQRCountdown(expires, at('2026-12-18T18:05:00Z'))).toBe('Gerando outro QR…')
  })
})

describe('needsNewLoginQR', () => {
  const expires = '2026-12-18T18:02:00Z'
  const asked = Date.parse('2026-12-18T18:00:00Z')
  const at = (iso: string) => Date.parse(iso)

  it('keeps the QR while it holds', () => {
    expect(needsNewLoginQR(expires, asked, at('2026-12-18T18:01:59Z'))).toBe(false)
  })

  it('asks for another once it expired', () => {
    expect(needsNewLoginQR(expires, asked, at('2026-12-18T18:02:00Z'))).toBe(true)
  })

  it('waits between asks when the QR arrives expired, as on a clock ahead of the server', () => {
    const late = at('2026-12-18T18:10:00Z')
    expect(needsNewLoginQR(expires, late, late + 9_000)).toBe(false)
    expect(needsNewLoginQR(expires, late, late + 10_000)).toBe(true)
  })
})
