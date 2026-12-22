'use server'

import { AuthError } from 'next-auth'
import {
  LoginExpired,
  NotAnAdmin,
  ServerUnavailable,
  signIn,
  TooManyLoginAttempts,
  TooManyLoginCodes,
  WrongLoginCode,
} from '@/auth'
import { startLogin } from '@/lib/account-api'
import { LOCKOUT_MINUTES } from '@/lib/login-attempts'

export type LoginState = { error?: string }

export type EmailLoginStart =
  { ok: true; requestId: string; pollSecret: string; email: string } | { ok: false; error: string }

/** The device name the email and the account's sessions show for the panel. */
const PANEL_DEVICE = 'Painel de administração'

export async function startEmailLogin(
  _previous: EmailLoginStart | null,
  formData: FormData,
): Promise<EmailLoginStart> {
  const email = String(formData.get('email') ?? '').trim()
  if (!email) return { ok: false, error: 'Digite o seu e-mail.' }

  const result = await startLogin({ email, device_name: PANEL_DEVICE, typed_code: true })
  if (!result.ok) return { ok: false, error: result.error }
  if (!('request_id' in result.data)) {
    return { ok: false, error: 'Não há conta com este e-mail.' }
  }
  return {
    ok: true,
    requestId: result.data.request_id,
    pollSecret: result.data.poll_secret,
    email,
  }
}

/** Why a code didn't sign in. over says the request takes no other. */
export type CodeRefusal = { error: string; over: boolean }

/** Redirects into the panel with the right code. */
export async function finishEmailLogin(
  requestId: string,
  pollSecret: string,
  code: string,
): Promise<CodeRefusal> {
  try {
    await signIn('email', { requestId, pollSecret, code, redirectTo: '/dashboard' })
  } catch (error) {
    if (error instanceof WrongLoginCode) {
      return { over: false, error: 'Código errado. Confira o e-mail mais novo.' }
    }
    if (error instanceof TooManyLoginCodes) {
      return { over: false, error: 'Códigos errados demais. Espere alguns minutos.' }
    }
    if (error instanceof NotAnAdmin) {
      return { over: true, error: 'Essa conta não é de administrador.' }
    }
    if (error instanceof ServerUnavailable) {
      return { over: false, error: 'O servidor não respondeu. Tente de novo em instantes.' }
    }
    if (error instanceof LoginExpired || error instanceof AuthError) {
      return { over: true, error: 'Esse código não vale mais. Peça outro.' }
    }
    // A successful sign-in redirects by throwing, so it must propagate.
    throw error
  }
  return { over: true, error: 'O login não terminou. Peça outro código.' }
}

export async function authenticate(_previous: LoginState, formData: FormData): Promise<LoginState> {
  const username = String(formData.get('username') ?? '').trim()
  const password = String(formData.get('senha') ?? '')

  if (!username || !password) {
    return { error: 'Preencha usuário e senha.' }
  }

  try {
    await signIn('credentials', { username, senha: password, redirectTo: '/dashboard' })
  } catch (error) {
    if (error instanceof TooManyLoginAttempts) {
      return {
        error: `Tentativas erradas demais. Tente de novo em ${LOCKOUT_MINUTES} minutos.`,
      }
    }
    if (error instanceof AuthError) {
      return { error: 'Usuário ou senha incorretos.' }
    }
    throw error
  }

  return {}
}
