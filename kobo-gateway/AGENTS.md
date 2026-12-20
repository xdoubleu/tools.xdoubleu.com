# kobo-gateway/ — macOS menu-bar helper

Configures a USB-mounted Kobo for the books page. **Separate Go module** because its menu bar is cgo + Objective-C → [kobo-gateway](../docs/books/engineering/kobo-gateway.md). `make help` lists targets (macOS only; `make test` needs no DB).

## Map

- `cmd/kobo-gateway/` — entry, menu bar (`menubar_darwin.*`; `menubar_other.go` keeps Linux/CI green), app bundle assets.
- `internal/kobogateway/` — the loopback HTTPS server; no AppKit. `conf.go` is the only parser of `Kobo eReader.conf`.
- `cmd/kobo-sign/` — self-update signing; self-update itself lives in `../selfupdate`.

## Red zones

- **AppKit only on the main thread**: reach it from `//export` callbacks or `runOnMain`.
- **Never echo the raw `Origin` header**; echo the matched allowlist entry.
- Self-update installs only binaries verifying against the compiled-in key.
- Keep `Info.plist`'s `LSMinimumSystemVersion` in step with Go's minimum macOS.
- CI lints on macOS: run `make lint/darwin` too.
- Kobo firmware behaviour (this helper and the server side in `api/apps/books/kobo`) cannot be verified in CI: say so in the PR; the owner's retest on a device is acceptance.
