# AGENTS.md

Guidance for coding agents in this repository. The READMEs are the reference for how things work and how to run them; this file holds what they don't: the owner's decisions, invariants the code relies on, and gotchas.

## Decisions vs. current state

The code grew faster than its conventions. Only the rules under **Decisions** were made by the owner. Everything else — naming, language, patterns, and the rationale written in `panel/README.md` and code comments — is current state, not precedent. Keep it working, but don't extend it as a standard; when a choice isn't covered below, ask.

## Decisions

- **English in code, Brazilian Portuguese for people.** Identifiers, comments, commit messages, database collections, fields and stored values, HTTP routes, env vars, and output only operators read (logs, flag help, script and Makefile output) are in English. Strings the end user reads — client TUI and CLI messages, panel UI — are in Brazilian Portuguese, keeping established technical terms (download, upload, peer, RTT, handshake); stored values are translated when the panel renders them.
- **Markdown docs are in Brazilian Portuguese** — READMEs and `docs/` — so the team reads them easily. Agent instruction files (`AGENTS.md`, `CLAUDE.md`, `panel/AGENTS.md`) are in English.
- **Domain terms have one English name each**, listed in `docs/glossary.md`. Name new code from it.
- **Renames keep the old name working.** When a route, JSON key, ticket field, env var, flag, file on disk or in the volume, or Mongo collection, field or value gets a new name, the code accepts both and the pair goes into `docs/legacy.md` in the same PR, creating the file if it doesn't exist. Legacy is removed in one pass, when the owner judges every user has migrated; until then Mongo keeps its old names.
- **DRY and Clean Code** are the standards for architecture and code organization.
- **Comments only where they are necessary.** A comment earns its place by saying what the code can't: why a surprising choice was made, a non-obvious constraint or gotcha, a contract with another component. Clear code stays uncommented. Keep each comment short and each fact in one place — not restated at every call site, in the package doc and in the README.
- **Release tags are semver versions** (`v1.2.3`), never dates: clients update only to a higher semver, so a date tag would outrank every later version.
- **Every change follows `docs/process.md`:** grill → spec → tickets → TDD → independent review before the PR opens → end-to-end on the branch with the latest `main` merged in → merge by the agent once CI is green and the review has no open hard finding (no deploy) → the block of merged PRs on the preview → production, run by the agent, with a summary to the owner afterwards (the owner delegated merges and deploys). The skills for each stage are in `.claude/skills/` (`grill`, `to-spec`, `to-tickets`, `implement`, `tdd`, `review`, `diagnose`): use them. Nothing reaches production without an end-to-end round that passed.
- **Commits:** `type(scope): description`, in English. Scopes: `client`, `android`, `panel`, `provisiond`, `server`, `tray`, `docs`, `contracts` (Go and TypeScript changed together), `ci`.

## Where things are

Three deliverables talking over the network; the layout is in `README.md` → *Estrutura do repositório*, the architecture diagrams in `README.md` → *Arquitetura*.

- **Client** (`cmd/shade` + `internal/`; the binary was `govpn` before Shade and `discord-go-vpn` before v2, see `docs/legacy.md`): runs the whole Discord process inside a WireGuard tunnel (a network namespace on Linux, the WireSock WFP filter on Windows), so gateway and media leave from the same IP. The **Android app** (`android/` + `mobile/`) is the same client on a phone.
- **`provisiond`** (`cmd/provisiond` + `internal/provisiond/`): runs on the VPS through `server/`. Hands out short-lived WireGuard peer leases, collects metrics, serves the live SSE and the admin routes, and is the panel's only way to the database. Reference: `server/README.md` → *Referência* (routes, env vars, volume files, timings and limits).
- **Panel** (`panel/`): Next.js 16 on a Cloudflare Worker (`@opennextjs/cloudflare`), admin-only, at `vpn.bumaruf.dev`. Reference: `panel/README.md`. Its `panel/AGENTS.md` applies there.

## Checks

The `Makefile` header lists its targets; the panel's are its `package.json` scripts. CI (`.github/workflows/ci.yml`) runs `make test` (which also vets for Android and runs gobind on `mobile/`), `go test ./...` on Windows, `make lint`, `make e2e` (the real shade against a real provisiond, as root) and the panel's `lint`, `typecheck`, `format:check`, `test` and `build`: keep them green before pushing. The owner decided the apps are built only for a release (`release.yml`) or a test build (`test-build.yml`), not on every push, so CI never compiles the Kotlin, the Wails app or the server image: after changing `android/`, `cmd/shade-app` or `server/Dockerfile`, run `make android`, `make app` or a `docker build` yourself where you can, or say that it is unchecked. A push to `main` deploys nothing: the owner decided production goes out in blocks of merged PRs, through `deploy.yml` run by hand (server, then panel; it refuses a commit not on `main` or whose CI didn't pass). A pull request touching `panel/` gets a Workers Preview.

- The gofmt check in `make test` skips `.claude/worktrees/` and `panel/`.
- The `GOOS=windows` vet catches a broken `_windows.go` from Linux; only the Windows CI job runs its tests.
- CI sets no secrets, so the integration tests skip there. Each one's command is in its file comment:
  - `internal/provisiond/auth/auth_integration_test.go` and `internal/provisiond/store/panel_integration_test.go`: `MONGODB_INTEGRATION=1` + `MONGODB_URI`. They drop `invites` in `vpn_auth_test` and the whole `vpn_panel_test` on the cluster the URI points to.
  - `internal/provisiond/auth/interop_test.go`: `TICKET_INTEROP` + `TICKET_SECRET`.

## Client

Flow: `main.go` → `app.Run` → `startup.Run` (`update.Install`, then the `.conf` or `connectiontoken.Ensure`) → `supervisor.Run` → on each connection, `profile.Open` + `transport.New`. The lease that validated the connection token is handed to the supervisor's first connection; reconnections lease afresh. Startup runs inside the screen, started from its `Init`, so a terminal that can't draw falls back to plain text before anything ran; `startup.Reporter` is implemented by both. A release `update.Install` wrote is relaunched only after the screen closes.

- **Linux install** (`install.sh` fetches the release and hands over to `shade system install`, `internal/sysinstall`, which also moves an install under an old name at the service's start, see `docs/legacy.md`): a root systemd unit runs `shade service -user <owner>` (`internal/service`), idle until a client connects over the socket in the unit's `RuntimeDirectory` (`control.SocketPath`, or `LegacySocketPath` under the old unit) (JSON lines, `internal/control`; only root and the owner pass `SO_PEERCRED`). It stands in for sudo by setting `SUDO_USER`/`SUDO_UID` and the session env the client sends, which `internal/discord` and `osuser` already read; the unit's `XDG_CONFIG_HOME` puts the token in `/var/lib/shade` (`/var/lib/govpn` under `legacy_install`). `KillMode=process` keeps the Discord it opened alive when it stops. The tray (`internal/trayapp`, `fyne.io/systray`) and the screen are clients; with the socket up, `shade` without `-c`/`-token` draws the service's tunnel (`ui.Options.Detached`). The tray and that screen each hold a per-session lock (`internal/platform/instance`), and the tray opens a terminal only while no screen holds `app.PanelLock`; the screen ends with its context, so a closed terminal frees the lock. The service updates at each connect from idle and relaunches; the tray re-execs when the service's version differs.
- **`ui`** is Bubble Tea v2. It reads `Status` from `Updates()` and polls `Supervisor.Reading()` (traffic, RTT) once a second; only transports implementing `transport.Meter` (netns, vpnservice) report traffic, never WireSock.

- **`supervisor`** owns the tunnel. The UI and the tray only read `Status` snapshots from `Updates()`, which drops frames instead of blocking. A dropped session is closed (transport, then lease) before the next attempt, because both transports tear down by fixed name; backoff 3s→30s; after 3 consecutive failures `StateFallback` hands Discord back to the normal network and keeps retrying. Every connection that comes up reopens Discord inside it; on exit Discord reopens outside. A lease gone for good (`profile.ErrLeaseLost`: a 410, or failed renewals spanning its TTL) ends the session like a drop.
- **`transport`** is the `Transport` interface with its adapters (`netns_linux.go`, `wiresock_windows.go`); the implementations live in `transport/netns` and `transport/wiresock`. Transports never write to the terminal, which the TUI owns: `Start` reports through `transport.Reporter` into `Status.Progress` and `Status.Warning`.
- **`profile`**: a `.conf` in the folder wins; otherwise a lease from provisiond with a fresh key pair each run (in memory on Linux; through a temp file WireSock reads on Windows), renewed every 60s, released on `Close`, TLS pinned to the self-signed certificate's fingerprint. Teardown: transport before lease. `profile/profiletest` is the fake provisiond the tests share.
- **Connection token** (`dgv1_` + unpadded base64url of `{server, fingerprint, invite}`): binaries embed nothing. `Parse` rejects malformed tokens locally; only a 401/403 on the validation lease discards the saved token, while no answer keeps it.
- **`update`**: a release build trusts only the ed25519 `publicKey` compiled in, replaces itself and relaunches (`VPN_UPDATE_RELAUNCHED` stops a loop); `dev` never updates; any failure only warns. `cmd/updatesign sign` refuses a key that doesn't match `publicKey`.
- **Rooms** (v2): `apiclient` talks to `/v2` with no pinning (the server has a public certificate). The account session (`session.json`) lives in the person's own config folder; the Linux service never stores it and only borrows it through `control.OpRoomsUp` to run `roomsupervisor` on the `shade0` interface (`rooms`, wireguard-go in-process). Each room address carries the room's prefix length, so each room's route picks its own source address.
- **User-facing errors** go through `errtext.Translate` before a person reads them.
- **Per-platform files**: a `_linux.go`/`_windows.go` function called from untagged code needs an `_other.go` stub. Packages imported only from tagged files (`transport/netns`, `transport/wiresock`, `platform/tray`) have none.
- **Windows service** (`shade service install`): installs a copy at `%ProgramFiles%\Shade\shade.exe` as the service `shade` (`internal/servicemove`, which also swaps a service under the old name `govpn` for it before that one serves, see `docs/legacy.md`) and runs it as the same `internal/service` under the SCM as SYSTEM, behind the named pipe `control.PipeName` (go-winio; its SDDL is the only access check). Discord opens in the console session through `CreateProcessAsUser` (`discord.RestartAsUser` detects SYSTEM). The `.exe` manifest is `asInvoker`; without a reachable service, `main` relaunches elevated (`console.EnsureElevated`). An update exits the service with a nonzero code so the SCM recovery action (with `SetRecoveryActionsOnNonCrashFailures`) starts the new binary.
- **Desktop app** (`cmd/shade-app`, Wails v3, `-tags app` only, so `make test`/`make lint` never need CGO or GTK): a client of the service like the tray, holding the account session and lending it with `OpRoomsUp`. Everything but the window lives in `internal/desktop` (tested without Wails); the frontend calls its methods by name (`main.service.<Method>`, `main.shell.<Method>`) and listens to its events, so a renamed Go method breaks `frontend/src/api.ts` silently. `frontend/` embeds as `dist/`, built by `make app-web`; go.mod ignores the folder for its `node_modules`. The Linux build links GTK 4 + WebKitGTK 6 through CGO, so releases ship it for amd64 only. `update.Install` also replaces a `shade-app` (or `govpn-app`) beside the binary (manifest key `GOOS/GOARCH/app`).
- `wintun.dll` is embedded from `internal/rooms/wintun/<arch>.dll`, which `make wintun` (run by `make dist`) downloads at a pinned SHA-256; builds without it need the DLL beside the `.exe`.

## Android

- `mobile/` is the gomobile-bound API: `Connect`/`ConnectFile` start the desktop's `supervisor` with `internal/transport/vpnservice` and a no-op `RestartDiscord`. gomobile binds only basic types: lists cross as comma-separated strings, errors carry already-translated text. `gobind -lang=java ./mobile` checks a signature change without the NDK.
- `android/` only draws and owns the VPN: `TunnelService` implements the Go `Host` and is the only writer of `Tunnel`. The VPN allows only `com.discord`, so the app's own sockets stay outside it. The owner decided the phone gets no rooms: only Discord's tunnel, leased with a token, a `.conf` or the account. The theme copies `panel/app/globals.css` tokens; keep them in step.
- `android` satisfies the `linux` build tag: a `_linux.go` file that must stay off Android needs `&& !android`.

## Panel

- **The panel never connects to Mongo.** Pages and Server Actions use the repositories in `panel/lib/` (`invites.ts`, `devices.ts`, `usage.ts`, `audit.ts`), which call provisiond's panel data routes through `readProvisiond`/`writeProvisiond` (`lib/provisiond.ts`, `Bearer VPN_PANEL_SECRET`). provisiond holds the only pool of Atlas connections: a Worker can't keep one between requests, and a Durable Object doesn't run near the cluster (sa-east-1). Only the Node scripts (`npm run setup`, `merge-devices`) use the driver. `server/Dockerfile` bundles `scripts/setup.ts` with esbuild for `server/deploy.sh`, which runs it on the VPS at every deploy: it and what it imports must stay plain Node, and the files it imports are listed in the Dockerfile.
- Failed logins are counted per address in the `LOGIN_ATTEMPTS` Workers KV namespace, failing open.
- `lib/env.ts` is the only reader of `process.env` outside tests: an empty value counts as unset. OpenNext copies the Worker's env into `process.env` once per isolate, so a changed secret may need a code deploy to show up.
- Nothing in the Worker may load a native `.node` module (hence argon2 from `@noble/hashes`). `cloudflare-env.d.ts` is generated from `wrangler.jsonc` (gitignored); `typecheck` and `build` generate it first.
- Admin API routes, Server Actions and the dashboard layout check `requireAdmin()`.
- Styling is Tailwind v4 with shadcn/ui (dark only): theme tokens in `app/globals.css`, shadcn components in `components/ui` (`npx shadcn add <name>`). A test fake used by more than one test is `lib/fake-*.ts`.

## provisiond

- `cmd/provisiond/main.go` only parses flags and wires `internal/provisiond/`. `config` is the only env reader; `store/names.go` holds every Mongo name (the panel's `lib/mongo-names.ts` must match the names it uses); shared test fakes live in `wireguardtest` and `authtest`.
- **Leases live in memory.** On SIGTERM they are saved to `leases.json` and the next start adopts the unexpired ones whose peer is still on wg0, so a deploy reconnects nobody; `metrics.Collector.Resume` keeps their usage from counting twice. Timings and the orphan-peer case: `server/README.md` → *Tempos e limites*.
- **Every access is an invite (a v1 token) or an account.** Every lease registers a device keyed by its invite or account + label + `os_user`, ignoring case; when the key finds nothing, the lease adopts the same machine's device stored without an OS user or under another owner, and moves it here, so its usage history stays whole. The unique index behind the key is created by the panel's `npm run setup`, and its collation must match `deviceCollation` in `store`.
- **Mongo is where invites are checked**, not only metrics: provisiond exits at startup without the database, because a 401 makes clients discard their saved token while a server that is down doesn't. Later, an invite in the 60s cache keeps working with Atlas down; an uncached one gets a 503, which isn't cached.
- The collector reads `wg show dump` every 1s, feeds the SSE hub, and queues writes on `store.Writer`, which sends them from its own goroutine so a slow Atlas never delays the tick. Live data never goes through the database.
- Shutdown order (`service.run`): HTTP server, then the collector's unsaved usage, then the `store.Writer` flush, then Mongo; the Compose `stop_grace_period` must cover those timeouts.
- Admin route groups answer 404 to any method while their own secret isn't configured, checking the secret before their mux matches the method. `PANEL=0` only stops `server/provisiond-up.sh` from generating `VPN_PANEL_SECRET`.

## Contracts between Go and TypeScript

These break only in production, silently: change one side, change the other, and run the interop or integration test.

- **Invite hash**: `panel/lib/token.ts` (SHA-256) ↔ `internal/provisiond/auth/auth.go`.
- **Connection token**: `panel/lib/connection-token.ts` (from `PROVISIOND_LEASE_URL` and `PROVISIOND_FINGERPRINT`) ↔ `internal/connectiontoken/token.go`.
- **SSE ticket**: `panel/lib/ticket.ts` ↔ `ValidateTicketAt` in `internal/provisiond/auth/ticket.go` (`{uid, role, exp}`, unpadded base64url JSON + HMAC-SHA256 with `VPN_LIVE_SECRET`).
- **Visitor address**: `panel/lib/visitor.ts` ↔ `visitorSignature` in `internal/provisiond/httpapi/visitor.go` (`<exp>.` + unpadded base64url HMAC-SHA256 of `visitor:<addr>:<exp>` with `VPN_PANEL_SECRET`), pinned with the header names by `testdata/contracts/visitor-signature.json`.
- `VPN_PANEL_SECRET` and `VPN_LIVE_SECRET` hold the same value in the panel's Worker secrets and on the server.
- **Wire shapes** (lease request and response, admin action response, the panel data routes, SSE snapshot, ticket, connection token) are fixtures in `testdata/contracts/`, checked against the Go types by `internal/contracttest` and against the TypeScript types by `panel/lib/contracts.test.ts` (enforced by `npm run typecheck`). A wire change updates the fixture, and both sides follow.
