# Reading

How books are read and tracked across devices.

## Reading positions are format-neutral, translated server-side, and the most recently read wins

**Why.** A book is read on a Kobo (converted KEPUB, positions are `kobo.X.Y` spans)
and in the web reader (original EPUB through Readium, or PDF). Each device
can be offline for a while and report late. Percent alone isn't enough: the
Kobo firmware reopens at the cover without a `Location`, and a percent lands
on a different paragraph in each format.

- **Neutral position.** `book_reading_state.position` stores
  `{"href","offset"}` for EPUB/KEPUB or `{"page"}` for PDF.
  - `href` is the content document path from the EPUB manifest, relative to
    the zip root (the Readium reading-order link, minus its `res/` prefix).
  - `offset` counts UTF-16 code units of that section's `body.textContent`
    before the position.
  - `page` is 1-based.
  - The raw Kobo bookmark stays in `kobo_location`. Every write replaces the
    whole row; a Kobo write also stores its translated `position`.
- **Server-side translation.** The server maps between forms:
  - KEPUB span ↔ EPUB offset, against the KEPUB's EPUB source file.
    kepubify's HTML5 parser changes a little text (whitespace after
    `</body>`, a `<pre>`'s leading newline, CDATA, `<noscript>`, U+FFFD), so
    each document's two texts are aligned with a bounded diff, not assumed
    equal. Ambiguous characters match late, so a span after dropped text
    lands on its own text.
  - Kobo → neutral: on a `KoboSpan` PUT, `Source` resolves exact →
    case-insensitive → unique path suffix, and `offset` is the span's start.
  - Neutral → Kobo: the span containing, or nearest before, `offset` (the
    first of spans sharing a start), sent with the zip-root path as `Source`.
  - Span maps are built lazily and kept in an in-memory LRU keyed by KEPUB
    file, converter version and source file. Only states the device lacks
    are translated. A request waits up to 3 s; past that a PUT's `position`
    is filled in once the map is built, and a sync holds that book's
    `ChangedReadingState` back for up to 5 min, then sends percent only.
  - Span ↔ PDF page, at page precision. The PDF converter marks where each
    page starts with `<span epub:type="pagebreak" id="pdfpage-N">`, inside
    the paragraph when one continues from the page before, plus a
    `page-list` nav; kepubify keeps both.
    - A PDF-sourced KEPUB's map is built from the KEPUB alone, so offsets
      are its own text's.
    - Its neutral form is `{page}`: a span maps to the page whose anchor
      precedes it, and a page to the first span at or after its anchor (a
      page with no anchor, such as a blank one, uses the nearest page before
      it).
    - `GetReadingState` and `TranslateReadingPosition` return both `{page}`
      and the KEPUB's `{href, offset}`, so the web reader resumes either
      file at the page.
  - A regenerated PDF-sourced KEPUB can renumber its spans, so until a
    device is sent the current KEPUB its bookmarks belong to the old one.
    - Such a PUT stores no position.
    - The sync that sends the replacement (`ChangedEntitlement`) re-derives
      the bookmark from the stored page, or sends percent only. It also
      clears `kobo_location`, so the bumped state goes out again on the next
      sync, translated from the page.
    - An EPUB source's spans are stable, because kepubify is deterministic.
  - Clients send and store only their own form, so an offline write can be
    translated when it replays.
- **Most recently read wins.** Each write carries `read_at`: the web's client
  time, or the Kobo bookmark's `LastModified`.
  - The upsert applies a write only if `read_at` is newer than the stored
    `read_at` (`updated_at` for older rows). It checks this atomically, in
    `ON CONFLICT … WHERE`.
  - A write without `read_at` counts as now, and a future `read_at` is
    clamped to now.
  - A rejected write is a no-op, not an error.
  - A newer write may move backwards, and its percent becomes the library
    progress.
- **Kobo guard.** A Kobo write with no location, or at 0%, still never
  lowers the percent. Those writes come from re-downloads and opens, not
  from reading.
- **Web reader.**
  - Opening seeks to the stored position if it fits the open file,
    otherwise to the percent.
  - It saves 2 s after the last page turn, and flushes on hide, pagehide and
    close. Saves queue in the outbox ([engineering/web](../engineering/web.md#offline-writes-go-through-a-client-outbox-with-client-generated-ids)), so offline reading syncs
    later; hide and pagehide also send directly, since the page may be
    frozen or killed first.
  - The relocates fired while opening are never saved, so opening a book
    doesn't overwrite a Kobo position.

**Rejected.**

- **CFI as the stored position**: EPUB-only and tied to one file's DOM, so it
  can't map to a KEPUB span or a PDF page.
- **Client-side translation**: every client would need both files, and an
  offline write would be translated against whatever the client had cached.
- **Furthest position wins** (the old #1889 guard for everything): rereading
  an earlier chapter would never sync.
- **Server receive time wins**: a device that syncs late would overwrite
  newer reading done elsewhere.

## A physical copy's page is mapped through its EPUB, and synced as a `physical` reading state

**Why.** A book owned on paper and as an EPUB is read in both. A page typed in by hand
moved nothing, and Kobo/web reading never moved the page. Positions are
format-neutral and the most recent read wins ([product/reading](reading.md#reading-positions-are-format-neutral-translated-server-side-and-the-most-recently-read-wins)).
The catalog's page count may describe a different edition than the user's.

- **Scope:** a book tagged `own-physical` with a ready EPUB. A KEPUB
  converted from a PDF is excluded, since its positions are PDF pages.
- **Per-copy details** on `user_books`, editable in the progress dialog:
  - page count (default: the catalog's)
  - page where the text starts (default 1)
  - anchors `{page, href, offset}`, picked from the EPUB's TOC
- **Mapping** runs over the EPUB's linear spine, in [product/reading](reading.md#reading-positions-are-format-neutral-translated-server-side-and-the-most-recently-read-wins) offsets:
  1. **Print page markers.** These are the page list (nav or NCX), else
     `pagebreak` markers in the text. They map arabic page labels exactly,
     and roman front matter maps to the first arabic page.
  2. **Otherwise, interpolation.** Pages are linear between anchors: the
     text-start page at the body matter (the `bodymatter` landmark, else the
     guide's `text`, else the spine start), the user's anchors, and page count
     + 1 at the end of the text.
     - A user anchor replaces a default it conflicts with, and anchors out of
       order are dropped.
     - A page maps to its first offset and an offset maps to the page it's on,
       so a page round-trips.
- **Physical → digital.**
  - Saving a page writes a reading state with source `physical`, the
    translated `{href, offset}` and the client's save time as `read_at`.
  - It skips the library's percent switch, because the page is already the
    library progress.
  - The Kobo and the web reader follow it through the existing translation.
  - Past the 3 s budget, it is stored at once with the page's percent, and
    its position is filled in once the EPUB is parsed. A digital write waiting
    on the same parse then can't move `current_page` off the entered page.
  - A page saved unchanged isn't a new read, so it writes nothing.
- **Digital → physical.**
  - After a web or Kobo write, or a Kobo position backfill, `current_page` is
    set in the background.
  - It only applies while that write is still the newest state, so it never
    overwrites a later page entry.
  - `GetReadingState` adds the page and the first sentence there, with block
    elements spaced apart, for "Continue on page ~N".
- **Text model.** Parsed lazily from the EPUB and kept in a 4-entry LRU,
  built the same way as span maps (slots, singleflight, empty on a broken
  file, pending only within the grace).

**Rejected.**

- **Physical page as the stored position:** a third form every translator
  would need. Mapping to `{href, offset}` reuses [product/reading](reading.md#reading-positions-are-format-neutral-translated-server-side-and-the-most-recently-read-wins)'s Kobo path
  unchanged.
- **Catalog page count only:** it is often another edition's, and
  interpolation is then off by whole chapters.
- **Updating `current_page` on read:** the library list shows it without
  reading the state.
- **OCR of a photographed page:** a possible follow-up, not needed for
  page-level sync.

## Books and games own their stats; the Today summary is platform

**Why.** Public dashboard share links were capability URLs published on a personal site.
They also returned more than a read-only view needs: the public RPCs reused the
internal protos, so a token holder got the owner's internal `userId`, private
tags and second-precision timestamps, and the tokens themselves were stored in
plaintext.

That public surface was the only reason for a separate `dashboard` app. What was
left of it besides sharing was the signed-in Today summary, which aggregates
seven apps, and two owner stats pages reading only `books`/`feeds` and `games`.

- **Public sharing is gone.** No share tokens, no `global.profile_shares`, no
  `Public*DashboardService`. Sharing a stats page means sending the link that
  requires an account.
- **Stats pages belong to their app:** `web/app/books/stats` and
  `web/app/games/stats`, served by `books.v1` and `games.v1`. No redirects from
  the old `/dashboard/{reading,games}` paths.
- **The Today summary is platform:** `home.v1.HomeService` in
  `api/internal/platform/home`. It declares one port per app block and filters
  each block by the caller's app access. The adapters live in `api/cmd/api`, so
  `platform/home` imports no app package.
- The `dashboard_get_today` MCP tool is dropped with the app.

### Amendment: feeds

Feeds has no stats page or section tabs: per-feed item count, read rate and cadence show on each Manage feeds row, and `/feeds/stats` redirects to `/feeds?sheet=manage`. The 90-day chart is dropped.

**Rejected.**

- **Seven per-app Today RPCs** — clean, but seven new proto surfaces for one
  page.
- **Compose Today on the client from existing RPCs** — no today-meals query
  exists (`ListPlans` plus per-plan paging), and the movies "new season" flag is
  server-computed, so the page would have lost blocks.
- **Keep a `dashboard` app for the summary alone** — an app with one read RPC and
  no schema is platform's job, not an app's.
