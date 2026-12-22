import NextAuth, { CredentialsSignin } from 'next-auth'
import Credentials from 'next-auth/providers/credentials'
import { z } from 'zod'
import { authConfig } from './auth.config'
import { enterLoginCode, logoutSession } from './lib/account-api'
import { accountName } from './lib/account-name'
import { verifyAdmin } from './lib/admin'
import { recheckAdmin } from './lib/admin-recheck'
import { clientAddress } from './lib/client-address'
import { adminUsername } from './lib/env'
import { clearFailedLogins, loginBlocked, recordFailedLogin } from './lib/login-attempts'

export class TooManyLoginAttempts extends CredentialsSignin {
  code = 'too_many_attempts'
}

/** The request still takes another code. */
export class WrongLoginCode extends CredentialsSignin {
  code = 'wrong_code'
}

export class TooManyLoginCodes extends CredentialsSignin {
  code = 'too_many_codes'
}

export class LoginExpired extends CredentialsSignin {
  code = 'expired'
}

export class NotAnAdmin extends CredentialsSignin {
  code = 'not_admin'
}

export class ServerUnavailable extends CredentialsSignin {
  code = 'unavailable'
}

const emailLoginSchema = z.object({
  requestId: z.string().min(1).max(128),
  pollSecret: z.string().min(1).max(256),
  code: z.string().regex(/^\d{6}$/),
})

const passwordSchema = z.object({
  username: z.string().min(1).max(64),
  senha: z.string().min(1).max(256),
})

/**
 * Admins sign in like everyone else: provisiond emails a code and the panel sends it back,
 * as the app does. The account session it hands over is closed at once, since the panel keeps
 * its own JWT.
 */
const emailLogin = Credentials({
  id: 'email',
  credentials: { requestId: {}, pollSecret: {}, code: {} },
  async authorize(raw) {
    const parsed = emailLoginSchema.safeParse(raw)
    if (!parsed.success) throw new LoginExpired()

    const result = await enterLoginCode({
      request_id: parsed.data.requestId,
      poll_secret: parsed.data.pollSecret,
      code: parsed.data.code,
    })
    if (!result.ok) {
      if (result.status === 422) throw new WrongLoginCode()
      if (result.status === 429) throw new TooManyLoginCodes()
      throw result.status === 0 || result.status >= 500
        ? new ServerUnavailable()
        : new LoginExpired()
    }
    const { status, session_token: token, account } = result.data
    if (status !== 'approved' || !token || !account) throw new LoginExpired()

    await logoutSession(token)
    if (account.role !== 'admin') throw new NotAnAdmin()
    return {
      id: account.id,
      role: 'admin' as const,
      name: accountName(account),
      email: account.email,
    }
  },
})

/** The v1 password, kept while ADMIN_USERNAME is set so a server without email isn't locked out. */
const passwordLogin = Credentials({
  id: 'credentials',
  credentials: { username: {}, senha: {} },

  // Checked here rather than in the login form's action, since the credentials callback route
  // can be posted to directly.
  async authorize(raw, request) {
    const address = clientAddress(request.headers)
    if (await loginBlocked(address)) throw new TooManyLoginAttempts()

    const parsed = passwordSchema.safeParse(raw)
    const admin = parsed.success ? await verifyAdmin(parsed.data.username, parsed.data.senha) : null
    if (!admin) {
      await recordFailedLogin(address)
      return null
    }

    await clearFailedLogins(address)
    return { id: admin.id, role: 'admin' as const, name: admin.name }
  },
})

export function passwordLoginEnabled(): boolean {
  return Boolean(adminUsername())
}

export const { handlers, auth, signIn, signOut } = NextAuth({
  ...authConfig,
  callbacks: {
    ...authConfig.callbacks,
    // Here and not in auth.config.ts: the proxy only reads the JWT, and must not call provisiond
    // on every request.
    async jwt(params) {
      return recheckAdmin(authConfig.callbacks.jwt(params), Date.now())
    },
  },
  providers: passwordLoginEnabled() ? [emailLogin, passwordLogin] : [emailLogin],
})
