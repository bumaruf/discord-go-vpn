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
  class LoginPending extends AuthError {}
  class LoginExpired extends AuthError {}
  class NotAnAdmin extends AuthError {}
  class ServerUnavailable extends AuthError {}
  class TooManyLoginAttempts extends AuthError {}
  return { signIn, LoginPending, LoginExpired, NotAnAdmin, ServerUnavailable, TooManyLoginAttempts }
})

afterEach(() => vi.clearAllMocks())

describe('startEmailLogin', () => {
  it('asks provisiond for a login as the panel', async () => {
    startLogin.mockResolvedValue({
      ok: true,
      data: { request_id: 'r', poll_secret: 's', code: '4821', expires_at: '' },
    })
    const form = new FormData()
    form.set('email', ' otavio@exemplo.com ')

    expect(await startEmailLogin(null, form)).toEqual({
      ok: true,
      requestId: 'r',
      pollSecret: 's',
      code: '4821',
      email: 'otavio@exemplo.com',
    })
    expect(startLogin).toHaveBeenCalledWith({
      email: 'otavio@exemplo.com',
      device_name: 'Painel de administração',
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
  it('keeps waiting while the email is not approved', async () => {
    const { LoginPending } = await import('@/auth')
    signIn.mockRejectedValue(new LoginPending())
    expect(await finishEmailLogin('r', 's')).toEqual({ state: 'pending' })
  })

  it('stops for an account that is not an admin', async () => {
    const { NotAnAdmin } = await import('@/auth')
    signIn.mockRejectedValue(new NotAnAdmin())
    expect(await finishEmailLogin('r', 's')).toEqual({
      state: 'failed',
      error: 'Essa conta não é de administrador.',
    })
  })

  it('lets the redirect of a successful sign-in through', async () => {
    const redirect = new Error('NEXT_REDIRECT')
    signIn.mockRejectedValue(redirect)
    await expect(finishEmailLogin('r', 's')).rejects.toBe(redirect)
  })
})
