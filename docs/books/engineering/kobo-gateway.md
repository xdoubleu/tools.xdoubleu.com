# kobo-gateway

The macOS menu-bar helper that connects a Kobo to the library.

## Intent

- Its own Go module, so the server build carries no cgo or AppKit.
- It listens on loopback HTTPS with a self-signed certificate trusted once, because Safari blocks plain-HTTP loopback from an HTTPS page.
- The menu bar is a small hand-written Objective-C file behind cgo; everything else stays in Go.
- Login is a plain LaunchAgent that restarts it after a crash but not after Quit.

## Not

- A Go AppKit binding: the maintained ones crash on current Go or pull a large layer for a small surface.
- Login-item APIs that need a newer macOS, or that kill the calling process.
