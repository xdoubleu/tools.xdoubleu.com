# kobo-gateway/ — native macOS menu-bar helper

Sets up a USB-mounted Kobo for Books sync and keeps itself updated through Sparkle.

## Map

- `Sources/KoboGatewayCore/` — the loopback HTTPS server, Kobo config parser/device writer, TLS cert/trust, and Keychain update-key store (no AppKit, tested).
- `Sources/KoboGateway/` — menu bar, login item, notifications, and the Sparkle updater that sends the Keychain key as `Authorization: Bearer`.
- `Assets/` — `Info.plist` template and icons; `scripts/package.sh` builds the app, DMG, zip, and signed appcast (`Vendor/` is fetched by `scripts/fetch-sparkle.sh`).
- `Tests/` — Swift Testing tests for the core logic.

## Red zones

- Loopback HTTPS only on `127.0.0.1`, strict Origin allowlist (echo only the matched origin), JSON-only POSTs.
- The Pocket ID key lives only in the macOS Keychain and is sent as a bearer token to Books' `/downloads/kobo-gateway/` feed; Sparkle verifies the EdDSA-signed feed/archive with the compiled `SUPublicEDKey`.
- Kobo firmware behaviour cannot be verified in CI: the owner's retest on a device is acceptance.
