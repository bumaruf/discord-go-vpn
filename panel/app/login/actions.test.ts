import { afterEach, describe, expect, it, vi } from 'vitest'
import { finishEmailLogin, startEmailLogin } from './actions'

const signIn = vi.hoisted(() => vi.fn())
const startLogin = vi.hoisted(() => vi.fn())
vi.mock('@/lib/account-api', () => ({ startLogin }))
vi.mock('next-auth', () => {
  class AuthError extends Error {}
  return { AuthError }
})
vi.mock('@/auth', async () => {
  const { AuthError } = await import('next-auth')
  class WrongLoginCode extends AuthError {}
  class LoginExpired extends AuthError {}
  class TooManyLoginCodes extends AuthError {}
  class NotAnAdmin extends AuthError {}
  class ServerUnavailable extends AuthError {}
  class TooManyLoginAttempts extends AuthError {}
  return {
    signIn,
    WrongLoginCode,
    TooManyLoginCodes,
    LoginExpired,
    NotAnAdmin,
    ServerUnavailable,
    TooManyLoginAttempts,
  }
})

afterEach(() => vi.clearAllMocks())

describe('startEmailLogin', () => {
  it('asks provisiond for a login as the panel', async () => {
    startLogin.mockResolvedValue({
      ok: true,
      data: { request_id: 'r', poll_secret: 's', expires_at: '' },
    })
    const form = new FormData()
    form.set('email', ' otavio@exemplo.com ')

    expect(await startEmailLogin(null, form)).toEqual({
      ok: true,
      requestId: 'r',
      pollSecret: 's',
      email: 'otavio@exemplo.com',
    })
    expect(startLogin).toHaveBeenCalledWith({
      email: 'otavio@exemplo.com',
      device_name: 'Painel de administração',
      typed_code: true,
    })
  })

  it('refuses an email without account, which would need a key', async () => {
    startLogin.mockResolvedValue({ ok: true, data: { access_key_required: true } })
    const form = new FormData()
    form.set('email', 'x@y.z')
    expect(await startEmailLogin(null, form)).toEqual({
      ok: false,
      error: 'Não há conta com este e-mail.',
    })
  })

  it("shows provisiond's refusal", async () => {
    startLogin.mockResolvedValue({ ok: false, status: 404, error: 'e-mail sem conta' })
    const form = new FormData()
    form.set('email', 'x@y.z')
    expect(await startEmailLogin(null, form)).toEqual({ ok: false, error: 'e-mail sem conta' })
  })
})

describe('finishEmailLogin', () => {
  it('takes another code after a wrong one, until the request is over', async () => {
    const { LoginExpired, WrongLoginCode } = await import('@/auth')
    signIn.mockRejectedValueOnce(new WrongLoginCode())
    expect(await finishEmailLogin('r', 's', '000000')).toMatchObject({ over: false })
    signIn.mockRejectedValueOnce(new LoginExpired())
    expect(await finishEmailLogin('r', 's', '000000')).toMatchObject({ over: true })
  })

  it('stops for an account that is not an admin', async () => {
    const { NotAnAdmin } = await import('@/auth')
    signIn.mockRejectedValue(new NotAnAdmin())
    expect(await finishEmailLogin('r', 's', '482913')).toEqual({
      over: true,
      error: 'Essa conta não é de administrador.',
    })
  })

  it('lets the redirect of a successful sign-in through', async () => {
    const redirect = new Error('NEXT_REDIRECT')
    signIn.mockRejectedValue(redirect)
    await expect(finishEmailLogin('r', 's', '482913')).rejects.toBe(redirect)
  })
})
