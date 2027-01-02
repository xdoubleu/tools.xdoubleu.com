# Books: product

The owner's Goodreads, without the social side: one place for everything read, on any device or on paper.

## Intent

- Track what the owner has read and wants to read, owned as their own data rather than a company's.
- Reading digital (laptop, phone, Kobo) and physical combine into one library and one reading position per book. EPUB and PDF originals are both kept: PDFs suit figure-heavy books on a laptop or tablet, EPUB on a phone or Kobo.
- Measure how much is read, as a nudge to read more.
- For the owner only.

## Components

- **Library** (web app and api): finding, adding and organising books, their sources and series, and reading EPUB and PDF in the browser. Opened books are kept on the device for offline reading and listed in settings to read or remove.
- **Kobo sync**: the api answers a Kobo as if it were Kobo's own store, enriching it with the owner's library and positions. Kobo's store keeps working: books bought there are read there and stay in sync.
- **kobo-gateway**: a Mac helper that sets up a USB-connected Kobo once, so it talks to the Kobo sync.
- **Conversion**: EPUB and PDF books are converted for the Kobo so they read and sync as well as store books, including PDF page anchors and positions.

## Not

- Writing to Wikidata automatically: series missing there are listed for the owner to add by hand.
- Replacing Kobo's store or cloud: buying books there stays possible.
- Social features: sharing what was read waits for ActivityPub.

## Direction

- Share a finished book or a rating with friends over ActivityPub.
- Wikidata as the base for book metadata.
- Offline writes start with a reading position and one simple toggle, queued on the device and synced when back online.

## Tried and rejected

So nothing here is tried again without a new reason.

**Reading position**

- The furthest position wins: rereading would never sync.
- Server receive time wins: a late sync would overwrite newer reading.
- OCR of a photographed page: not needed for page-level sync.

**Series sources**

- Replacing Hardcover now: Wikidata covered too little.
- Open Library: added nothing Wikidata lacks.

**Off-the-shelf**

- Booklore or BookOrbit: a separate reader and file library breaks one library and one position per book, and their Java or Node service is heavy for the VPS.
