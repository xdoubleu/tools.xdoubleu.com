# Books vision

The owner's Goodreads, without the social side: one place for everything read, on any device or on paper.

## Intent

- Track what the owner has read and wants to read, owned as their own data rather than a company's.
- Reading digital (laptop, phone, Kobo) and physical combine into one library and one reading position per book.
- Measure how much is read, as a nudge to read more.
- For the owner only.

## Components

- **Library** (web app and api): finding, adding and organising books, their sources and series, and reading them in the browser.
- **Kobo sync**: the api answers a Kobo as if it were Kobo's own store, enriching it with the owner's library and positions. Kobo's store keeps working: books bought there are read there and stay in sync.
- **kobo-gateway**: a native Swift Mac helper that sets up a USB-connected Kobo once, so it talks to the Kobo sync. It updates through Sparkle, signed with a key that stays with the owner.
- **Conversion**: books are converted for the Kobo so they read and sync as well as store books.

## Not

- Writing to Wikidata automatically: series missing there are listed for the owner to add by hand.
- Replacing Kobo's store or cloud: buying books there stays possible.
- Social features: sharing what was read waits for ActivityPub.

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

**Series sources**

- Replacing Hardcover now: Wikidata covered too little.
- Open Library: added nothing Wikidata lacks.

**Reading position**

- The furthest position wins: rereading would never sync.
- Server receive time wins: a late sync would overwrite newer reading.
- OCR of a photographed page: not needed for page-level sync.

## Direction

- Share a finished book or a rating with friends over ActivityPub.
