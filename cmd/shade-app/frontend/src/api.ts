import { Call, Events } from '@wailsio/runtime'

// The Go side is internal/desktop (bound as main.service) and cmd/shade-app's
// shell (main.shell); these types mirror their JSON.

export type Account = { id: string; email: string; nickname: string; role: string }

export type NetworkState = 'no_service' | 'off' | 'connecting' | 'connected' | 'retrying' | 'unavailable'

export type Network = {
  state: NetworkState
  addresses?: string[]
  direct?: string[]
  error?: string
}

export type Discord = {
  phase: 'idle' | 'starting' | 'running'
  label: string
  healthy: boolean
  tunneled: boolean
  progress?: string
  error?: string
  since?: string
  rtt_ms: number
  metered: boolean
  down: number
  up: number
}

export type State = {
  logged_in: boolean
  account: Account
  server: string
  server_host?: string
  default_server: string
  network: Network
  discord: Discord
  version: string
  pages?: string
  host_name?: string
  /** The service is installed but stopped: restartService starts it. */
  service_stopped: boolean
  saved_connection_token: boolean
}

export type Member = {
  account_id: string
  nickname: string
  address: string
  owner: boolean
  /** Reachable in this room. */
  online: boolean
  /** Connected, with this room turned off. Both are false without a connection. */
  switched_off: boolean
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

export type RoomEvent = {
  id: string
  room_id: string
  room_name: string
  kind: string
  actor_id: string
  actor_nickname: string
  target_id?: string
  target_nickname?: string
  detail?: string
  at: string
}

export type LoginForm = { server: string; email: string; invite_code: string; nickname: string }
export type LoginStarted = { email: string; code: string; expires_at: string }
export type LoginResult = { error?: string }
export type LoginQR = { code: string; expires_at: string }
export type Link = { kind: 'signup' | 'room'; code: string; server?: string; server_host?: string }
export type Settings = { auto_discord: boolean; autostart_set: boolean }

export type TransferStage = 'offered' | 'claimed' | 'connecting' | 'moving' | 'done' | 'failed' | 'cancelled'

export type Transfer = {
  id: string
  role: 'sender' | 'receiver'
  stage: TransferStage
  code?: string
  expires_at?: string
  peer?: string
  files: number
  bytes: number
  progress?: { path: string; file: number; files: number; done: number; total: number }
  /** Where a receiver saves, and the names the dragged files and folders got there. */
  dir?: string
  saved?: string[]
  error?: string
}

const core = (method: string, ...args: unknown[]) => Call.ByName(`main.service.${method}`, ...args)
const shell = (method: string, ...args: unknown[]) => Call.ByName(`main.shell.${method}`, ...args)

export const api = {
  state: (): Promise<State> => core('State'),
  startLogin: (form: LoginForm): Promise<LoginStarted> => core('StartLogin', form),
  cancelLogin: (): Promise<void> => core('CancelLogin'),
  logout: (): Promise<void> => core('Logout'),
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
  activity: async (): Promise<RoomEvent[]> => (await core('Activity')) ?? [],
  takeLink: (): Promise<Link | null> => core('TakeLink'),
  /** The screen the window showed before reopening in a new version, or empty. */
  reopenedScreen: (): Promise<string> => core('ReopenedScreen'),
  setScreen: (screen: string): Promise<void> => core('SetScreen', screen),
  /** A pasted room link (or the invitation text around it) opens like a clicked one. */
  openLink: (text: string): Promise<boolean> => core('OpenLink', text),
  networkUp: (): Promise<void> => core('NetworkUp'),
  networkDown: (): Promise<void> => core('NetworkDown'),
  discordConnect: (): Promise<void> => core('DiscordConnect'),
  discordDisconnect: (): Promise<void> => core('DiscordDisconnect'),
  restartService: (): Promise<void> => core('RestartService'),
  transfers: async (): Promise<Transfer[]> => (await core('Transfers')) ?? [],
  sendFiles: (paths: string[], turnOnRooms: boolean): Promise<Transfer> => core('SendFiles', paths, turnOnRooms),
  claimTransfer: (code: string, turnOnRooms: boolean): Promise<Transfer> => core('ClaimTransfer', code, turnOnRooms),
  acceptTransfer: (id: string): Promise<void> => core('AcceptTransfer', id),
  declineTransfer: (id: string): Promise<void> => core('DeclineTransfer', id),
  cancelTransfer: (id: string): Promise<void> => core('CancelTransfer', id),
  dismissTransfer: (id: string): Promise<void> => core('DismissTransfer', id),
  settings: (): Promise<Settings> => core('Settings'),
  saveSettings: (s: Settings): Promise<void> => core('SaveSettings', s),
  copyText: (text: string): Promise<boolean> => shell('CopyText', text),
  autostart: (): Promise<boolean> => shell('Autostart'),
  setAutostart: (on: boolean): Promise<void> => shell('SetAutostart', on),
}

/** Listens to an event from internal/desktop; returns the unsubscribe. */
export function on<T>(
  name: 'state' | 'login' | 'rooms' | 'link' | 'transfers' | 'files_dropped',
  fn: (data: T) => void,
): () => void {
  return Events.On(name, (ev: { data: unknown }) => {
    const data = Array.isArray(ev.data) && ev.data.length === 1 ? ev.data[0] : ev.data
    fn(data as T)
  })
}

/** The text of a failed call: the Go side already translated it. */
export function errorText(err: unknown): string {
  if (err instanceof Error) return err.message
  if (typeof err === 'string') return err
  return 'algo deu errado'
}
