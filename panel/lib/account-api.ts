import 'server-only'

import { provisiondUrl } from './provisiond-url'
import { visitorHeaders } from './visitor'

// provisiond's public account routes (/v2/auth/*), which the panel calls like the app does: for
// the admin's own login and the Autorizar page of a v1 app's email.

const TIMEOUT_MS = 5000

/** POST /v2/auth/login (testdata/contracts/auth-login-request-typed.json). */
export interface LoginRequest {
  email: string
  device_name: string
  /** The panel asks for the emailed code, so the login answers with none to show. */
  typed_code: true
}

/** testdata/contracts/auth-login-response-typed.json */
export interface StartedLogin {
  request_id: string
  poll_secret: string
  expires_at: string
}

/** testdata/contracts/auth-login-response-key-required.json: the email has no account. */
export interface AccessKeyRequired {
  access_key_required: boolean
}

export type LoginResponse = StartedLogin | AccessKeyRequired

/** POST /v2/auth/code (testdata/contracts/auth-code-request.json), answered as an approved poll. */
export interface CodeRequest {
  request_id: string
  poll_secret: string
  code: string
}

/** testdata/contracts/account.json */
export interface AccountJSON {
  id: string
  email: string
  nickname: string
  role: string
}

/** testdata/contracts/auth-poll-response.json */
export interface PollResponse {
  status: 'pending' | 'approved' | 'consumed'
  session_token?: string
  account?: AccountJSON
}

/** POST /v2/auth/link and /confirm (testdata/contracts/auth-link-request.json). */
export interface LinkRequest {
  token: string
}

/** testdata/contracts/auth-link-response.json */
export interface LinkResponse {
  email: string
  device_name: string
  code: string
  signup: boolean
  expires_at: string
}

/**
 * POST /v2/auth/login-qr (testdata/contracts/auth-login-qr-response.json). Only the apps call the
 * login QR routes; the panel keeps their wire shapes in step with provisiond.
 */
export interface LoginQrResponse {
  code: string
  expires_at: string
}

/**
 * POST /v2/auth/login-qr/redeem (testdata/contracts/auth-login-qr-redeem-request.json), answered
 * like an approved poll (PollResponse).
 */
export interface LoginQrRedeemRequest {
  code: string
  device_name: string
}

/** A refusal provisiond explained in Portuguese, or `unavailable` when it didn't answer. */
export type ApiResult<T> = { ok: true; data: T } | { ok: false; status: number; error: string }

async function call<T>(
  method: 'GET' | 'POST',
  path: string,
  body?: unknown,
  token?: string,
): Promise<ApiResult<T>> {
  const url = provisiondUrl(path)
  if (!url) return { ok: false, status: 0, error: 'O painel não sabe o endereço do servidor.' }
  try {
    const response = await fetch(url, {
      method,
      headers: {
        ...(await visitorHeaders()),
        ...(body === undefined ? {} : { 'Content-Type': 'application/json' }),
        ...(token ? { Authorization: `Bearer ${token}` } : {}),
      },
      body: body === undefined ? undefined : JSON.stringify(body),
      cache: 'no-store',
      signal: AbortSignal.timeout(TIMEOUT_MS),
    })
    if (!response.ok) {
      const text = (await response.text()).trim()
      return { ok: false, status: response.status, error: text || 'O servidor recusou o pedido.' }
    }
    return { ok: true, data: (await response.json()) as T }
  } catch {
    return { ok: false, status: 0, error: 'Não consegui falar com o servidor agora.' }
  }
}

export function startLogin(request: LoginRequest) {
  return call<LoginResponse>('POST', '/v2/auth/login', request)
}

export function enterLoginCode(request: CodeRequest) {
  return call<PollResponse>('POST', '/v2/auth/code', request)
}

export function readLoginLink(token: string) {
  const body: LinkRequest = { token }
  return call<LinkResponse>('POST', '/v2/auth/link', body)
}

export function confirmLoginLink(token: string) {
  const body: LinkRequest = { token }
  return call<{ ok: boolean }>('POST', '/v2/auth/confirm', body)
}

export function logoutSession(sessionToken: string) {
  return call<{ ok: boolean }>('POST', '/v2/auth/logout', undefined, sessionToken)
}
