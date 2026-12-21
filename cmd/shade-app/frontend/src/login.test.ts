import { describe, expect, it } from 'vitest'
import loginLinks from '../../../../testdata/contracts/login-qr-link.json'
import {
  codeBoxes,
  codeLabel,
  countdownText,
  emailError,
  loginIntro,
  loginLink,
  loginQRCountdown,
  loginQRExpiry,
  loginRequestExpiry,
  needsNewLoginQR,
  nicknameError,
  requestExpired,
  serverLabel,
  v1Notice,
} from './login'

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
  const expires = Date.parse('2026-12-18T12:10:00Z')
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

describe('loginRequestExpiry', () => {
  const asked = Date.parse('2026-12-18T12:00:00Z')

  it("is the server's expiry when the clocks agree", () => {
    expect(loginRequestExpiry('2026-12-18T12:09:59Z', asked)).toBe(Date.parse('2026-12-18T12:09:59Z'))
  })

  it('holds ten minutes from the ask on a clock off from the server', () => {
    const tenMinutesLater = Date.parse('2026-12-18T12:10:00Z')
    expect(loginRequestExpiry('2026-12-18T11:55:00Z', asked)).toBe(tenMinutesLater)
    expect(loginRequestExpiry('2026-12-18T13:10:00Z', asked)).toBe(tenMinutesLater)
  })
})

describe('requestExpired', () => {
  const expires = Date.parse('2026-12-18T12:10:00Z')

  it('turns with the text of the countdown', () => {
    expect(requestExpired(expires, Date.parse('2026-12-18T12:09:59Z'))).toBe(false)
    expect(requestExpired(expires, Date.parse('2026-12-18T12:10:00Z'))).toBe(true)
  })
})

describe('emailError', () => {
  it.each(['rafa@exemplo.com', '  rafa@exemplo.com ', 'rafa+shade@mail.exemplo.com.br'])('takes %j', (email) => {
    expect(emailError(email)).toBe('')
  })

  it.each([
    ['', 'Digite o seu e-mail.'],
    ['   ', 'Digite o seu e-mail.'],
    ['rafa', 'Confira o e-mail: falta o @.'],
    ['rafa.exemplo.com', 'Confira o e-mail: falta o @.'],
    ['@exemplo.com', 'Confira o e-mail: falta o que vem antes do @.'],
    ['rafa@', 'Confira o e-mail: falta o domínio, como exemplo.com.'],
    ['rafa@exemplo', 'Confira o e-mail: falta o domínio, como exemplo.com.'],
    ['rafa@.com', 'Confira o e-mail: falta o domínio, como exemplo.com.'],
    ['rafa@exemplo.', 'Confira o e-mail: falta o domínio, como exemplo.com.'],
    ['ra fa@exemplo.com', 'Confira o e-mail: ele não pode ter espaços.'],
  ])('says what is wrong with %j', (email, error) => {
    expect(emailError(email)).toBe(error)
  })
})

describe('nicknameError', () => {
  it('asks for a nickname', () => {
    expect(nicknameError('  ')).toBe('Escolha um apelido para as salas.')
    expect(nicknameError('Rafa')).toBe('')
  })

  it('asks for one the server takes', () => {
    expect(nicknameError(' R ')).toBe('O apelido precisa ter pelo menos 2 caracteres.')
    expect(nicknameError('Jo')).toBe('')
  })
})

describe('loginIntro', () => {
  it('says there is no password', () => {
    expect(loginIntro(null)).toBe('Sem senha: mandamos um link de entrada para o seu e-mail.')
  })

  it('names the signup link the server accepted, when it has a name', () => {
    expect(loginIntro('Turma do Valheim')).toBe(
      'Convite aceito (Turma do Valheim). Sem senha: mandamos um link de entrada para o seu e-mail.',
    )
    expect(loginIntro('')).toBe('Convite aceito. Sem senha: mandamos um link de entrada para o seu e-mail.')
  })
})

describe('v1Notice', () => {
  it('tells someone with a v1 token about the account and how to ask for the link', () => {
    expect(v1Notice({ logged_in: false, saved_connection_token: true }, false)).toEqual({
      title: 'O Shade mudou.',
      text: 'Agora cada pessoa tem a sua conta. Peça a quem te convidou um link para criar a sua; se já tem conta, é só entrar.',
    })
  })

  it('leaves the usual sign-in screen without a v1 token', () => {
    expect(v1Notice({ logged_in: false, saved_connection_token: false }, false)).toBeNull()
  })

  it('says nothing once signed in', () => {
    expect(v1Notice({ logged_in: true, saved_connection_token: true }, false)).toBeNull()
  })

  it('says nothing to someone already creating the account with a link', () => {
    expect(v1Notice({ logged_in: false, saved_connection_token: true }, true)).toBeNull()
  })
})

describe('loginLink', () => {
  // Go's apiclient.ParseLoginLink reads the same fixture.
  it.each(loginLinks)('carries $server and the code', ({ server, code, link }) => {
    expect(loginLink(server, code)).toBe(link)
  })
})

describe('loginQRExpiry', () => {
  const asked = Date.parse('2026-12-18T18:00:00Z')
  const twoMinutesLater = Date.parse('2026-12-18T18:02:00Z')

  it("is the server's expiry when the clocks agree", () => {
    expect(loginQRExpiry('2026-12-18T18:02:00Z', asked)).toBe(twoMinutesLater)
    expect(loginQRExpiry('2026-12-18T18:01:30Z', asked)).toBe(Date.parse('2026-12-18T18:01:30Z'))
  })

  it('never outlives the two minutes a login QR holds, on a clock behind the server', () => {
    expect(loginQRExpiry('2026-12-18T18:02:40Z', asked)).toBe(twoMinutesLater)
    expect(loginQRExpiry('2026-12-18T21:02:00Z', asked)).toBe(twoMinutesLater)
  })

  it('holds two minutes from the ask when it arrives already expired, on a clock ahead', () => {
    expect(loginQRExpiry('2026-12-18T17:00:00Z', asked)).toBe(twoMinutesLater)
  })
})

describe('loginQRCountdown', () => {
  const expiry = Date.parse('2026-12-18T18:02:00Z')
  const at = (iso: string) => Date.parse(iso)

  it('says how long the QR still holds', () => {
    expect(loginQRCountdown(expiry, at('2026-12-18T18:00:00Z'))).toBe('Vale por mais 2:00')
    expect(loginQRCountdown(expiry, at('2026-12-18T18:01:51.400Z'))).toBe('Vale por mais 0:08')
  })

  it('says a new one is on its way once it expired', () => {
    expect(loginQRCountdown(expiry, at('2026-12-18T18:02:00Z'))).toBe('Gerando outro QR…')
    expect(loginQRCountdown(expiry, at('2026-12-18T18:05:00Z'))).toBe('Gerando outro QR…')
  })
})

describe('needsNewLoginQR', () => {
  const asked = Date.parse('2026-12-18T18:00:00Z')
  const at = (iso: string) => Date.parse(iso)

  it('keeps the QR while it holds', () => {
    expect(needsNewLoginQR(at('2026-12-18T18:02:00Z'), asked, at('2026-12-18T18:01:59Z'))).toBe(false)
  })

  it('asks for another once it expired', () => {
    expect(needsNewLoginQR(at('2026-12-18T18:02:00Z'), asked, at('2026-12-18T18:02:00Z'))).toBe(true)
  })

  it('waits between asks when QRs expire at once, as on a clock just under two minutes ahead', () => {
    const expiry = asked + 1_000
    expect(needsNewLoginQR(expiry, asked, asked + 9_000)).toBe(false)
    expect(needsNewLoginQR(expiry, asked, asked + 10_000)).toBe(true)
  })
})
