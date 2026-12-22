import { Call, Events } from '@wailsio/runtime'
import { sentence } from './format'

// The Go side is internal/desktop (bound as main.service) and cmd/shade-app's
// shell (main.shell); these types mirror their JSON.

export type Account = { id: string; email: string; /** Empty until the person chooses one. */ nickname: string; role: string }

export type NetworkState = 'no_service' | 'off' | 'connecting' | 'connected' | 'retrying' | 'unavailable'

/** How traffic reaches a member; trying goes through the server while the direct path is looked for. */
export type PathKind = 'lan' | 'internet' | 'trying' | 'server'

export type Network = {
  state: NetworkState
  addresses?: string[]
  /** By account id. One missing is reached through the server. */
  paths?: Record<string, PathKind>
  error?: string
}

export type Discord = {
  phase: 'idle' | 'starting' | 'running'
  label: string
  healthy: boolean
  tunneled: boolean
  progress?: string
  error?: string
  /** A problem the tunnel runs despite. */
  warning?: string
  since?: string
  rtt_ms: number
  metered: boolean
  down: number
  up: number
}

export type State = {
  logged_in: boolean
  /** Signing out, which can take a while; nothing turns on meanwhile. */
  signing_out: boolean
  account: Account
  /** An account without a nickname really has none; until then the server is being asked. */
  account_checked: boolean
  server: string
  server_host?: string
  default_server: string
  network: Network
  /** The ids of the account's rooms turned off on this PC. */
  rooms_off: string[]
  discord: Discord
  version: string
  pages?: string
  /** What this account answers to in its rooms, where its name isn't taken. */
  host_name?: string
  /** The service is installed but stopped: restartService starts it. */
  service_stopped: boolean
  saved_connection_token: boolean
  /** Empty while the service, which keeps it, isn't there. */
  update_channel: UpdateChannel | ''
}

export type UpdateChannel = 'stable' | 'beta'

export type Member = {
  account_id: string
  nickname: string
  address: string
  owner: boolean
  online: boolean
  switched_off: boolean
  /** The room name this nickname gives is another member's in this room. */
  name_taken: boolean
}

export type Room = {
  id: string
  name: string
  code: string
  owner_id: string
  max_members: number
  subnet: string
  created_at: string
  members: Member[]
}

export type RoomPreview = {
  name: string
  code: string
  owner_nickname: string
  members: number
  max_members: number
}

export type LoginForm = { server: string; email: string; invite_code: string }
export type LoginStarted = { email: string; code: string; expires_at: string }
export type LoginResult = { error?: string }
export type LoginQR = { code: string; expires_at: string }
export type Link = { kind: 'signup' | 'room'; code: string; server?: string; server_host?: string }

export type TransferStage = 'starting' | 'offered' | 'claimed' | 'connecting' | 'moving' | 'done' | 'failed' | 'cancelled'

export type Transfer = {
  id: string
  role: 'sender' | 'receiver'
  stage: TransferStage
  code?: string
  expires_at?: string
  peer?: string
  /** The only file or folder at the top: absent when there are several, or before a receiver knows it. */
  name?: string
  folder?: boolean
  files: number
  bytes: number
  progress?: { done: number; total: number }
  /** Where a receiver saves, and the names the dragged files and folders got there. */
  dir?: string
  saved?: string[]
  error?: string
}

export type ShareOutcome = 'done' | 'cancelled' | 'refused' | 'no_path' | 'dropped' | 'file_changed' | 'disk' | 'too_large'

/** How a download through a share link went, for the person's report. */
export type ShareResult = {
  outcome: ShareOutcome
  bytes: number
  seconds: number
  connection?: 'lan_ipv4' | 'lan_ipv6' | 'internet_ipv4' | 'internet_ipv6'
  browser?: string
  /** This PC learned its public address, without which only its own network connects. */
  public_address: boolean
  system: string
}

/** A link that sends one file to a browser. */
export type ShareLink = {
  stage: 'preparing' | 'ready' | 'opened' | 'sending' | 'ended' | 'failed'
  url?: string
  expires_at?: string
  name: string
  size: number
  sent: number
  last?: ShareResult
  error?: string
}

const core = (method: string, ...args: unknown[]) => Call.ByName(`main.service.${method}`, ...args)
const shell = (method: string, ...args: unknown[]) => Call.ByName(`main.shell.${method}`, ...args)

export const api = {
  state: (): Promise<State> => core('State'),
  startLogin: (form: LoginForm): Promise<LoginStarted> => core('StartLogin', form),
  cancelLogin: (): Promise<void> => core('CancelLogin'),
  logout: (): Promise<void> => core('Logout'),
  updateNickname: (nickname: string): Promise<void> => core('UpdateNickname', nickname),
  /** The room name a nickname gives, "rafa.shade", or empty when it gives none. */
  roomName: (nickname: string): Promise<string> => core('RoomName', nickname),
  createLoginQR: (): Promise<LoginQR> => core('CreateLoginQR'),
  signupLink: (server: string, code: string): Promise<{ label: string }> => core('SignupLink', server, code),
  rooms: async (): Promise<Room[]> => (await core('Rooms')) ?? [],
  createRoom: (name: string, max: number): Promise<Room> => core('CreateRoom', name, max),
  previewRoom: (code: string): Promise<RoomPreview> => core('PreviewRoom', code),
  joinRoom: (code: string): Promise<Room> => core('JoinRoom', code),
  updateRoom: (id: string, name: string, max: number): Promise<Room> => core('UpdateRoom', id, name, max),
  kickMember: (id: string, accountId: string): Promise<Room> => core('KickMember', id, accountId),
  transferRoom: (id: string, accountId: string): Promise<Room> => core('TransferRoom', id, accountId),
  rotateCode: (id: string): Promise<Room> => core('RotateCode', id),
  leaveRoom: (id: string): Promise<void> => core('LeaveRoom', id),
  deleteRoom: (id: string): Promise<void> => core('DeleteRoom', id),
  /** Turns a room on or off on this PC, which remembers it; the "state" event follows. */
  switchRoom: (id: string, on: boolean): Promise<void> => core('SwitchRoom', id, on),
  takeLink: (): Promise<Link | null> => core('TakeLink'),
  /** The screen the window showed before reopening in a new version, or empty. */
  reopenedScreen: (): Promise<string> => core('ReopenedScreen'),
  setScreen: (screen: string): Promise<void> => core('SetScreen', screen),
  /** A pasted room link (or the invitation text around it) opens like a clicked one. */
  openLink: (text: string): Promise<boolean> => core('OpenLink', text),
  networkUp: (): Promise<void> => core('NetworkUp'),
  discordConnect: (): Promise<void> => core('DiscordConnect'),
  discordDisconnect: (): Promise<void> => core('DiscordDisconnect'),
  /** Resolves once the service saved it. */
  setUpdateChannel: (channel: UpdateChannel): Promise<void> => core('SetUpdateChannel', channel),
  restartService: (): Promise<void> => core('RestartService'),
  transfers: async (): Promise<Transfer[]> => (await core('Transfers')) ?? [],
  sendFiles: (paths: string[]): Promise<Transfer> => core('SendFiles', paths),
  /** Sends a stopped send's files again, from the start and with another code. */
  resendFiles: (id: string): Promise<Transfer> => core('ResendFiles', id),
  claimTransfer: (code: string): Promise<Transfer> => core('ClaimTransfer', code),
  acceptTransfer: (id: string): Promise<void> => core('AcceptTransfer', id),
  declineTransfer: (id: string): Promise<void> => core('DeclineTransfer', id),
  cancelTransfer: (id: string): Promise<void> => core('CancelTransfer', id),
  dismissTransfer: (id: string): Promise<void> => core('DismissTransfer', id),
  currentShareLink: (): Promise<ShareLink | null> => core('CurrentShareLink'),
  startShareLink: (path: string): Promise<void> => core('StartShareLink', path),
  closeShareLink: (): Promise<void> => core('CloseShareLink'),
  /** Without the system's title bar, the page draws the window's buttons and drags it. */
  frameless: (): Promise<boolean> => shell('Frameless'),
  minimiseWindow: (): Promise<void> => shell('MinimiseWindow'),
  /** Leaves the app in the tray. */
  closeWindow: (): Promise<void> => shell('CloseWindow'),
  /** Asks for files in the system's dialog; none when the person cancels. */
  pickFiles: async (): Promise<string[]> => (await shell('PickFiles')) ?? [],
  /** Asks for one file; empty when the person cancels. */
  pickFile: (): Promise<string> => shell('PickFile'),
  copyText: (text: string): Promise<boolean> => shell('CopyText', text),
  autostart: (): Promise<boolean> => shell('Autostart'),
  setAutostart: (on: boolean): Promise<void> => shell('SetAutostart', on),
}

/** Listens to an event from internal/desktop; returns the unsubscribe. */
export function on<T>(
  name: 'state' | 'login' | 'rooms' | 'link' | 'transfers' | 'share_link' | 'files_dropped',
  fn: (data: T) => void,
): () => void {
  return Events.On(name, (ev: { data: unknown }) => fn(ev.data as T))
}

/** Why a call failed, as the sentence a control shows. */
export const errorText = (err: unknown): string => sentence(errorReason(err))

/** The same, to go after other words: the Go side already translated it. */
export function errorReason(err: unknown): string {
  if (err instanceof Error) return err.message
  if (typeof err === 'string') return err
  return 'algo deu errado'
}
