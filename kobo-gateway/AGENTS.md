# kobo-gateway/ — macOS menu-bar helper

Configures a USB-mounted Kobo for the books page. **Separate Go module** because its menu bar is cgo + Objective-C, which Linux builds of `api` shouldn't carry → [engineering/kobo-gateway](../docs/engineering/kobo-gateway.md#kobo-gateways-menu-bar-is-hand-written-objective-c-behind-cgo).

## Structure

```text
cmd/kobo-gateway/
  main.go            # flags, Sentry, TLS bootstrap, self-update restart loop
  bundle.go          # runningInAppBundle(): .app vs raw dev binary
  menubar_darwin.go  # Go side of the menu bar: cgo calls, //export callbacks
  menubar_darwin.m/.h  # AppKit code; C bridge
  menubar_other.go   # !darwin || !cgo no-op stub (keeps Linux/CI green)
  notify.go, recover.go
  assets/            # Info.plist, icons, package.sh (.app/.dmg)
cmd/kobo-sign/       # self-update key generation and signing (CI)
internal/kobogateway/  # loopback HTTPS server; no AppKit
# self-update, updatesig, appbundle and notification live in ../selfupdate
```

`conf.go` is the only parser/serializer of `Kobo eReader.conf` — the browser never reads it (`web/lib/books/koboConf.ts` does only string checks).

## Runtime → [engineering/kobo-gateway](../docs/engineering/kobo-gateway.md#loopback-https-for-safari-and-a-launchagents-plist-over-smappservice)

- HTTPS on `127.0.0.1:41132` (`DefaultPort`): `GET /status`, `POST /configure|/revert|/update`, all via `Server.secure()` (host/origin allowlists, CORS, Private Network Access). HTTPS because Safari blocks secure pages fetching plain-HTTP loopback; the self-signed cert is trusted once via `EnsureTrusted`.
- `watcher.go` polls `FindKobos` for connect/disconnect. Login item is a `~/Library/LaunchAgents` plist with `KeepAlive`. `Updater.SelfUpdate` replaces the binary, re-signs, restarts via `open -n <bundle>`.
- **AppKit only on the main thread**: `init` locks it; Go reaches AppKit from `//export` callbacks or `runOnMain`.
- **Never echo the raw `Origin` header** — echo the matched allowlist entry.

## Building (macOS only)

`make build | dist | test | lint | lint/darwin | lint/fix` (`lint/darwin` is the Linux cross-lint of what CI sees on macOS, minus the cgo file). `make dist` needs `sips`/`iconutil`/`hdiutil`. `make test` is pure fs/httptest, no DB.

Go's linker sets the minimum macOS (13 for Go 1.27); keep `Info.plist`'s `LSMinimumSystemVersion` in step.

## Distribution

`build-kobo-gateway.yml` builds `kobo-gateway.dmg` and `kobo-gateway-darwin-arm64` (self-update target) on `macos-26`, and on `main` signs the latter into `kobo-gateway-darwin-arm64.sig` with `cmd/kobo-sign` (secret `KOBO_GATEWAY_SIGNING_KEY`). `SelfUpdate` installs only binaries verifying against the ed25519 key compiled in from variable `KOBO_GATEWAY_UPDATE_PUBKEY` (none disables self-update); `kobo-sign keygen` makes the pair; `build-api.yml` stages them into web's `public/downloads/`, which the api image serves. The build is cached, so its release can be older than the deploy — `KOBO_GATEWAY_RELEASE` tracks it → [engineering/ci-and-deploy](../docs/engineering/ci-and-deploy.md#release-is-a-runtime-container-env-compile-time-stamp-only-for-kobo-gateway), [engineering/ci-and-deploy](../docs/engineering/ci-and-deploy.md#split-kobo-gateways-cache-write-into-a-workflow_run-job-keep-the-artifact-handoff).
