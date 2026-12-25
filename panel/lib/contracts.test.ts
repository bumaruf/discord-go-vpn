import { afterEach, beforeEach, describe, expect, expectTypeOf, it, vi } from 'vitest'
import actionResponse from '../../testdata/contracts/action-response.json'
import liveSnapshot from '../../testdata/contracts/live-snapshot.json'
import panelAccountUsage from '../../testdata/contracts/panel-account-usage.json'
import panelAuditEntries from '../../testdata/contracts/panel-audit-entries.json'
import panelAudit from '../../testdata/contracts/panel-audit.json'
import panelDevices from '../../testdata/contracts/panel-devices.json'
import panelInvites from '../../testdata/contracts/panel-invites.json'
import panelUsage from '../../testdata/contracts/panel-usage.json'
import ticket from '../../testdata/contracts/ticket.json'
import adminAccounts from '../../testdata/contracts/admin-accounts.json'
import adminOverview from '../../testdata/contracts/admin-overview.json'
import adminSettings from '../../testdata/contracts/admin-settings.json'
import adminAccessKeyRequest from '../../testdata/contracts/admin-access-key-request.json'
import adminAccessKeyResponse from '../../testdata/contracts/admin-access-key-response.json'
import authCodeRequest from '../../testdata/contracts/auth-code-request.json'
import authLoginRequest from '../../testdata/contracts/auth-login-request.json'
import authLoginResponse from '../../testdata/contracts/auth-login-response.json'
import authKeyRequired from '../../testdata/contracts/auth-login-response-key-required.json'
import authLoginQrRedeemRequest from '../../testdata/contracts/auth-login-qr-redeem-request.json'
import authLoginQrResponse from '../../testdata/contracts/auth-login-qr-response.json'
import authSession from '../../testdata/contracts/auth-session-response.json'
import rooms from '../../testdata/contracts/rooms.json'
import type { AccountsResponse } from './accounts'
import type {
  AccessKeyRequired,
  CodeRequest,
  LoginQrRedeemRequest,
  LoginQrResponse,
  LoginRequest,
  SessionResponse,
  StartedLogin,
} from './account-api'
import type { OverviewResponse } from './overview'
import type { RoomsResponse } from './rooms'
import type { ServerSettings } from './settings-limits'
import type { CreateAccessKeyRequest } from './access-keys'
import type { AuditEntriesResponse, AuditRequest } from './audit'
import type { DevicesResponse } from './devices'
import type { InvitesResponse } from './invites'
import type { LivePeer, LiveSnapshot } from './live-snapshot'
import type { ActionResponse } from './provisiond'
import { issueTicket, type TicketPayload } from './ticket'
import type { AccountUsageResponse, UsageResponse } from './usage'

// The type assertions fail in `npm run typecheck`, not at runtime. toExtend is the
// `satisfies` check, which accepts a fixture that lost an optional key; MissingKeys
// catches that.
type MissingKeys<T, Fixture> = Exclude<keyof T, keyof Fixture>

describe('contract fixtures', () => {
  it('action response has exactly the ActionResponse keys', () => {
    expectTypeOf(actionResponse).toExtend<ActionResponse>()
    expectTypeOf<MissingKeys<ActionResponse, typeof actionResponse>>().toBeNever()
    expectTypeOf<MissingKeys<typeof actionResponse, ActionResponse>>().toBeNever()
  })

  describe('panel data routes', () => {
    type Invite = InvitesResponse['invites'][number]
    type Device = DevicesResponse['devices'][number]

    it('invites have exactly the InvitesResponse keys', () => {
      expectTypeOf(panelInvites).toExtend<InvitesResponse>()
      expectTypeOf<MissingKeys<Invite, (typeof panelInvites.invites)[number]>>().toBeNever()
      expectTypeOf<MissingKeys<(typeof panelInvites.invites)[number], Invite>>().toBeNever()
    })

    it('devices satisfy DevicesResponse', () => {
      expectTypeOf(panelDevices).toExtend<DevicesResponse>()
      expectTypeOf<MissingKeys<DevicesResponse, typeof panelDevices>>().toBeNever()
      // Optional keys are absent from the others, so only the first is checked whole.
      expectTypeOf<MissingKeys<Device, (typeof panelDevices.devices)[0]>>().toBeNever()
    })

    it('usage has exactly the UsageResponse keys', () => {
      expectTypeOf(panelUsage).toExtend<UsageResponse>()
      expectTypeOf<
        MissingKeys<UsageResponse['days'][number], (typeof panelUsage.days)[number]>
      >().toBeNever()
    })

    it('usage by account has exactly the AccountUsageResponse keys', () => {
      type Row = AccountUsageResponse['accounts'][number]
      type FixtureRow = (typeof panelAccountUsage.accounts)[number]
      expectTypeOf(panelAccountUsage).toExtend<AccountUsageResponse>()
      expectTypeOf<MissingKeys<Row, FixtureRow>>().toBeNever()
      expectTypeOf<MissingKeys<FixtureRow, Row>>().toBeNever()
    })

    it('the audit log has exactly the AuditEntriesResponse keys', () => {
      type Entry = AuditEntriesResponse['entries'][number]
      type FixtureEntry = (typeof panelAuditEntries.entries)[number]
      expectTypeOf(panelAuditEntries).toExtend<AuditEntriesResponse>()
      expectTypeOf<MissingKeys<Entry, FixtureEntry>>().toBeNever()
      expectTypeOf<MissingKeys<FixtureEntry, Entry>>().toBeNever()
    })

    it('the audit entry has exactly the AuditRequest keys', () => {
      expectTypeOf(panelAudit).toExtend<AuditRequest>()
      expectTypeOf<MissingKeys<AuditRequest, typeof panelAudit>>().toBeNever()
      expectTypeOf<MissingKeys<typeof panelAudit, AuditRequest>>().toBeNever()
    })
  })

  describe('v2 routes', () => {
    it('admin answers have exactly the panel types keys', () => {
      type Account = AccountsResponse['accounts'][number]
      expectTypeOf(adminAccounts).toExtend<AccountsResponse>()
      expectTypeOf<MissingKeys<Account, (typeof adminAccounts.accounts)[1]>>().toBeNever()
      expectTypeOf<MissingKeys<(typeof adminAccounts.accounts)[1], Account>>().toBeNever()
      expectTypeOf(adminOverview).toExtend<OverviewResponse>()
      expectTypeOf<MissingKeys<OverviewResponse, typeof adminOverview>>().toBeNever()
      expectTypeOf<MissingKeys<typeof adminOverview, OverviewResponse>>().toBeNever()
      // room_creation is a literal the JSON import widens, so settings compare the keys.
      expectTypeOf<MissingKeys<ServerSettings, typeof adminSettings>>().toBeNever()
      expectTypeOf<MissingKeys<typeof adminSettings, ServerSettings>>().toBeNever()
      type Room = RoomsResponse['rooms'][number]
      expectTypeOf(rooms).toExtend<RoomsResponse>()
      expectTypeOf<MissingKeys<Room, (typeof rooms.rooms)[number]>>().toBeNever()
      expectTypeOf<MissingKeys<(typeof rooms.rooms)[number], Room>>().toBeNever()
    })

    it('access keys have exactly the panel types keys', () => {
      expectTypeOf(adminAccessKeyRequest).toExtend<CreateAccessKeyRequest>()
      expectTypeOf<MissingKeys<CreateAccessKeyRequest, typeof adminAccessKeyRequest>>().toBeNever()
      expectTypeOf<
        MissingKeys<typeof adminAccessKeyResponse, ActionResponse & { key: string }>
      >().toBeNever()
    })

    it('account routes have exactly the panel types keys', () => {
      // The app alone sends a key.
      expectTypeOf<MissingKeys<LoginRequest, typeof authLoginRequest>>().toBeNever()
      expectTypeOf(authLoginResponse).toExtend<StartedLogin>()
      expectTypeOf<MissingKeys<typeof authLoginResponse, StartedLogin>>().toBeNever()
      expectTypeOf(authKeyRequired).toExtend<AccessKeyRequired>()
      expectTypeOf(authCodeRequest).toExtend<CodeRequest>()
      expectTypeOf<MissingKeys<typeof authCodeRequest, CodeRequest>>().toBeNever()
      expectTypeOf<MissingKeys<SessionResponse, typeof authSession>>().toBeNever()
    })

    it('login QR routes have exactly the panel types keys', () => {
      expectTypeOf(authLoginQrResponse).toExtend<LoginQrResponse>()
      expectTypeOf<MissingKeys<typeof authLoginQrResponse, LoginQrResponse>>().toBeNever()
      expectTypeOf(authLoginQrRedeemRequest).toExtend<LoginQrRedeemRequest>()
      expectTypeOf<MissingKeys<typeof authLoginQrRedeemRequest, LoginQrRedeemRequest>>().toBeNever()
    })
  })

  it('live snapshot satisfies LiveSnapshot', () => {
    expectTypeOf(liveSnapshot).toExtend<LiveSnapshot>()
    expectTypeOf<MissingKeys<LiveSnapshot, typeof liveSnapshot>>().toBeNever()
    expectTypeOf<MissingKeys<LivePeer, (typeof liveSnapshot.peers)[number]>>().toBeNever()
  })

  describe('ticket', () => {
    beforeEach(() => {
      vi.useFakeTimers()
      vi.setSystemTime((ticket.exp - 5 * 60) * 1000)
      vi.stubEnv('VPN_LIVE_SECRET', 'contract-secret')
    })

    afterEach(() => {
      vi.useRealTimers()
      vi.unstubAllEnvs()
    })

    // `role` is a Role literal and the JSON import widens it to string, so these compare the keys.
    it('has the TicketPayload keys', () => {
      expectTypeOf<MissingKeys<TicketPayload, typeof ticket>>().toBeNever()
      expectTypeOf<MissingKeys<typeof ticket, TicketPayload>>().toBeNever()
    })

    it('is the payload issueTicket signs', () => {
      const [body] = issueTicket(ticket.uid, 'admin').split('.')
      expect(JSON.parse(Buffer.from(body, 'base64url').toString('utf8'))).toEqual(ticket)
    })
  })
})
