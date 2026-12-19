# kobo-gateway

The macOS menu-bar helper.

## kobo-gateway is its own Go module

**Why.** The menu bar needs cgo and AppKit, which Linux builds of `api` must not carry.

- **Separate module** `tools.xdoubleu.com/kobo-gateway` with its own `go.sum`.

**Rejected.**

- **Keep it in `api`'s module**: every server build would carry an Objective-C dependency.

## Loopback HTTPS for Safari, and a LaunchAgents plist over `SMAppService`

**Why.** Two macOS constraints: Safari blocks an HTTPS page from fetching a plain-HTTP
loopback URL (Chrome exempts loopback), and `SMAppService` needs macOS 13 while
the app supports 12.0.

- **Listen on `https://127.0.0.1:41132`.** `EnsureCert` generates a self-signed
  ECDSA P-256 cert (10 years) and `EnsureTrusted` adds it to the login keychain
  via `security add-trusted-cert`, prompting once. Files live in
  `~/Library/Application Support/kobo-gateway`; delete `cert.pem`/`key.pem` to
  regenerate.
- **Plain `~/Library/LaunchAgents` plist** with
  `KeepAlive.SuccessfulExit: false`: launchd relaunches on any abnormal exit,
  including a crash, but not on a clean Quit.
  `EnsureInitialLoginItem` registers it once on first launch; afterwards only
  the menu toggle changes it. `SyncLoginItem` rewrites an enabled plist each
  launch **without `launchctl`**, since bootout would kill the caller.

**Rejected.**

- **Plain HTTP** — Safari refuses it.
- **`SMAppService`** — needs macOS 13.
- **`launchctl bootout`/`bootstrap` to apply changes** — kills the syncing process.

## Kobo-gateway's menu bar is hand-written Objective-C behind cgo

**Why.** darwinkit `SIGABRT`s under Go 1.25+ and has been dormant since 2024-07, so
[engineering/kobo-gateway](kobo-gateway.md#kobo-gateway-is-its-own-go-module) pinned the gateway to Go 1.24. That Go is end-of-life, and
govulncheck reported 26 reachable vulnerabilities in a binary that serves
HTTPS to browser pages.

- **A small Objective-C file (`menubar_darwin.m`, ARC) owns all AppKit and
  UserNotifications calls**, behind a C header. Go calls it through cgo, and
  it calls back into `//export` functions. Login items, conf handling and
  the server stay in Go.
- **Main thread only**: `init` locks the main goroutine to the main OS
  thread, `[NSApp run]` runs there, and Go hands work to it through
  `dispatch_async` on the main queue (`runOnMain`, a `cgo.Handle`).
- **No toolchain pin**: `go.mod` tracks the repo's Go via Renovate. Go 1.27
  requires macOS 13, so `LSMinimumSystemVersion` is 13.0.
- The stub builds for `!darwin || !cgo`. `make build` forces `CGO_ENABLED=1`,
  so a release can't ship that stub.

**Rejected.**

- **Fork darwinkit and fix #286**: keeps a large generated binding layer for
  six AppKit classes.
- **Another Go binding (e.g. a systray library)**: a new dependency for the
  same small surface, with no login-item or notification parity.
