# Books: engineering

How Books is built, and the technical decisions behind it. Functional behavior is in [product](product.md).

## Intent

- kobo-gateway is a native Swift app that updates through Sparkle, signed with a key that stays with the owner.
- The appcast and downloads are served from the platform's own storage, not from GitHub Releases.
- The web reader reads EPUB (Readium WebPub) and PDF; offline reading keeps the opened book's WebPub or PDF and reading position on the device.

## Tried and rejected

So nothing here is tried again without a new reason.

**kobo-gateway**

- Go with cgo and Objective-C: hoops for what Swift does directly.
- Our own self-updater: Sparkle is the maintained open-source standard.

**Positions**

- CFI: EPUB-only and tied to one file's DOM.
- Client-side translation: every client would need both files.
- The paper page as a third stored form: every translator would need it.

**Web reader**

- foliate-js: unstable on mobile, with blank pages and crashes and no upstream fix.
- Unzipping the EPUB in the browser: no OPF parser, and signed file URLs expire.
