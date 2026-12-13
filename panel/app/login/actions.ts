'use server'

import { AuthError } from 'next-auth'
import {
  LoginExpired,
  LoginPending,
  NotAnAdmin,
  ServerUnavailable,
  signIn,
  TooManyLoginAttempts,
} from '@/auth'
import { startLogin } from '@/lib/account-api'
import { LOCKOUT_MINUTES } from '@/lib/login-attempts'

export type LoginState = { error?: string }

export type EmailLoginStart =
  | { ok: true; requestId: string; pollSecret: string; code: string; email: string }
  | { ok: false; error: string }

/** The device name the email and the account's sessions show for the panel. */
const PANEL_DEVICE = 'Painel de administração'

export async function startEmailLogin(
  _previous: EmailLoginStart | null,
  formData: FormData,
): Promise<EmailLoginStart> {
  const email = String(formData.get('email') ?? '').trim()
  if (!email) return { ok: false, error: 'Digite o seu e-mail.' }

  const result = await startLogin({ email, device_name: PANEL_DEVICE })
  if (!result.ok) return { ok: false, error: result.error }
  return {
    ok: true,
    requestId: result.data.request_id,
    pollSecret: result.data.poll_secret,
    code: result.data.code,
    email,
  }
}

export type EmailLoginCheck = { state: 'pending' } | { state: 'failed'; error: string }

/** Called every few seconds by the code screen; redirects into the panel once approved. */
export async function finishEmailLogin(
  requestId: string,
  pollSecret: string,
): Promise<EmailLoginCheck> {
  try {
    await signIn('email', { requestId, pollSecret, redirectTo: '/dashboard' })
  } catch (error) {
    if (error instanceof LoginPending) return { state: 'pending' }
    if (error instanceof NotAnAdmin) {
      return { state: 'failed', error: 'Essa conta não é de administrador.' }
    }
    if (error instanceof ServerUnavailable) {
      return { state: 'failed', error: 'O servidor não respondeu. Tente de novo em instantes.' }
    }
    if (error instanceof LoginExpired || error instanceof AuthError) {
      return { state: 'failed', error: 'O pedido expirou. Peça outro e-mail.' }
    }
    // A successful sign-in redirects by throwing, so it must propagate.
    throw error
  }
  return { state: 'pending' }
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
