# Web

The SPA's offline model, reader and UI rules.

## Offline reads via a hand-written service worker and a persisted SWR cache

**Why.** The apps should work without a connection: pages and data seen online load
offline, and writes queue for later (#2135). Every page is `force-dynamic`
with a per-request CSP nonce. Data arrives as ConnectRPC POSTs through SWR,
which the HTTP cache and the Cache API can't key. Next's
`experimental.useOffline` only retries RSC navigations and Server Actions.

- **Service worker** (`lib/offline/serviceWorker.ts`): one self-contained
  function that `/sw.js` serves as `(${fn})(self, enabled)`,
  so Jest tests the real logic.
  - Navigations are network-first, falling back to the last saved copy, or an
    offline page if there is none. A saved page keeps its own CSP header and
    nonce together.
  - `/_next/static` is cache-first, since it is content-hashed.
  - An EPUB's WebPub (manifest and sections, served by the API) is kept by
    the page in the Cache API (`tools-webpub`), network-first, and warmed by
    the offline sync (`lib/books/webpubCache.ts`).
  - After each client-side route change, the page asks the worker to save its
    URL. These requests are throttled to once per 10 min per URL. Saving a
    page also caches the `/_next/static` assets it references.
- **Data**: an SWR middleware saves every successful fetch to IndexedDB. On a
  network error it resolves with the saved copy instead of failing, and the
  banner shows how old that copy is. Live-only and admin keys are excluded.
- **Books**: a file opened in the reader is stored in IndexedDB by book and
  format, with the version the library reports for it. The reader opens the
  stored copy until that version changes, and still opens it offline.
  - After each live library fetch, currently-reading books are downloaded
    one at a time in this device's chosen format. This is skipped offline
    or with data saver on. Each book's reader page and the reader modules
    are saved with it.
  - Stored files of finished or removed books are deleted. So is a book's
    other format (KEPUB vs original) once the stored choice's file is stored.
    Only a live library fetch triggers deletion, never a failed, cached or
    still-revalidating one.
- **Privacy**: signing out, or a different user ID appearing, wipes IndexedDB
  and the page cache. Entries older than 30 days are pruned; stored books
  are not, but `/books/settings` can remove them.
- **Kill switch**: with `OFFLINE_DISABLED=1`, `/sw.js` serves a worker that
  deletes its caches and unregisters itself.

**Rejected.**

- **Serwist**: precaches the build's static assets via a bundler plugin
  alongside Sentry's wrapper. That buys little when every page is per-user
  HTML.
- **Caching API responses in the worker**: POST bodies can't be Cache API
  keys, and the worker can't see the SWR keys.
- **`experimental.useOffline`**: doesn't cover SWR/Connect calls or full
  reloads.

## Offline writes go through a client outbox with client-generated IDs

**Why.** Some writes must work without a connection and reach the API later
([engineering/web](web.md#offline-reads-via-a-hand-written-service-worker-and-a-persisted-swr-cache) covers reads). They used to be direct Connect calls followed by an
SWR refetch, with nothing optimistic. Creates got their IDs from
`gen_random_uuid()`. That meant a replayed create could duplicate, and a
change made offline couldn't reference a row created offline. Refresh tokens
are single-use, so concurrent replays after the access token expires would
race each other and lose the session.

- **Outbox.** Writes are queued in IndexedDB as encoded protobuf requests and
  sent strictly in order, one at a time. A Web Lock (`tools-outbox`) keeps
  other tabs from sending at the same time.
  - Sending starts on load, on `online`, after each enqueue, and every 30
    seconds while anything is queued.
  - A network error stops the drain and keeps the queue.
  - `Unauthenticated` pauses the queue and asks the user to sign in again.
  - Any other rejection moves the write to a "couldn't sync" list the user
    dismisses.
  - Server errors are retried, at most 5 attempts.
- **Optimistic reducers.** Each write declares an idempotent `apply` per SWR
  key. It runs once against the cache when queued. The SWR middleware
  re-applies it to every fetched or saved response while the write is still
  queued, so a refetch never hides a pending change.
- **Last write wins.** Writes replay as sent, with no version checks.
- **Coalescing.** A write may name a key; queuing it drops a directly
  preceding write with the same key (e.g. reading positions per book).
- **Keepalive.** Small writes may send with `keepalive`, so a send started
  as the page unloads still arrives.
- **Client IDs.** A create used offline takes an optional client UUID. A
  repeat with the same ID returns the existing row, while an ID owned by
  someone else is `NotFound`. With no ID, the database generates one, as
  before.
- **Sign-out** sends what it can, then wipes the queue together with the
  saved data.

**Rejected.**

- **Background Sync**: not supported in iOS Safari.
- **Idempotency-key table**: adds a table and a cleanup job, and still
  doesn't let offline writes reference rows created offline.
- **Version checks with conflict UI**: more than a single family's data needs.

## The web reader renders EPUBs with Readium and PDFs with an in-house pdf.js pager

**Why.** foliate-js is unstable as a mobile web engine: it disclaims stability, was
only tested on WebKitGTK, and blank pages and PDF crashes on mobile had no
upstream fix. We carried a paginator patch, a pdf.js polyfill and a cache-bust
to keep it running.

- **EPUB**: Readium's `@readium/navigator` (`EpubNavigator`). The API serves a
  WebPub manifest and single zip entries for the caller's original EPUB
  (`/books/api/book/{id}/webpub/…`), built on the same OPF parsing the
  converter uses; the reader never unzips a blob.
- **PDF**: a thin pager on pdf.js (`pdfjs-dist` legacy build), one canvas per
  page, outline-based contents. Readium has no PDF navigator.
- **KEPUB**: not read on the web (Readium can't render it); it exists only for
  Kobo sync. The web reader opens the original EPUB or PDF.
- **Positions** stay format-neutral ([product/reading](../product/reading.md#reading-positions-are-format-neutral-translated-server-side-and-the-most-recently-read-wins)):
  `readium.ts` maps a locator's progression to a body-text offset and back.
- **Offline**: the offline sync warms the WebPub into the `tools-webpub`
  cache (network-first reads, cache fallback); sign-out clears it with the
  other `tools-` caches. The readers' chunks and the pdf.js worker are hashed
  build files, precached by the service worker.

**Rejected.**

- Keep foliate-js and patch it: each fix was another workaround on an
  unmaintained engine.
- Unzip the EPUB client-side into a Readium `Publication`: `@readium/shared`
  has no OPF parser, and presigned blob URLs expire.

## Web UI standards

- Enforced by:
  - `npm run lint`, which runs the ESLint raw-control bans and the local `ui/*` rules in `web/eslint-rules/` (`mobile-first-classes`, `theme-tokens`, `no-classname-template`, `touch-targets`, `use-primitives`, `field-labels`, `dialog-description`, `control-overrides`, `card-padding`, `shared-patterns`), their RuleTester tests (`test:eslint-rules`) and `generate:ui-catalog:check`.
  - `npm run build`, for the production bundle.
  - The `mobile-review` skill, whose `npm run mobile:audit` fails on overflow, sub-44px or crowded tap targets, and sub-16px inputs at 375x667, and reports layout shift while loading.
  - Review, for everything else.
- Audit: `npx playwright install chromium` once, then `npm run mobile:audit:local -- /trains /books/library` in `web/`. It builds `web/dist` if stale, runs the api on its own `mobile_audit` database (Postgres from `docker-compose up -d` in `api/`) and signs in as an admin; pages show empty states unless you seed rows. Against your own stack: `npm run mobile:audit -- … --base-url … --storage-state …`. Flags: `--expand`, `--json`, `--theme dark`, `--width`; it exits 1 on anything `broken`. `CHROMIUM_EXECUTABLE_PATH` reuses an installed Chromium. Pinch-zoom is disabled on purpose.
- Primitives the review checks for: clickable cards use `interactiveCardClass` (`web/components/ui/card.tsx`), slow taps show `CardLinkStatus`, async text is `Loading…`/`Saving…`; in the dark theme watch `text-muted` on cards.
- Issues: #1412, #1626

**Rule**

The same job uses the same primitive everywhere. The inventory is [`web/components/ui/README.md`](../../web/components/ui/README.md) (generated); if nothing fits, add a primitive rather than styling a raw element.

- **One height scale** (`components/ui/control.ts`): every control is 44px below `sm` and 36px from `sm`, so a row of controls lines up. `Button size="sm"`/`iconSm` stay 44px on phones and compact only from `sm` (32px, 28px), for dense rows and tables. Don't resize a control with `h-*`, `py-*` or text-size classes; a multi-line button uses `h-auto`. Fields are ≥16px. No fixed pixel sizes, no `vh` (use `dvh`), no bare `grid-cols-N≥3`.
- **Page structure.**
  - The shell is global navigation → [product/shell](../product/shell.md#one-global-navigation-sidebar-on-wide-screens-and-a-tab-bar-on-phones): a left sidebar from `lg` (Today, then apps by group from `web/lib/apps.ts`), below it a slim top bar with the account menu and a bottom `TabBar` (Today, three pinned apps, Apps); `--tab-bar-height` is reserved under the page, and full-screen pages (reader, presenter, shared dashboards) hide it. Settings, family, appearance and sign out live in the account menu; pages add no bar of their own.
  - `PageContainer size` sets the width; settings pages are `narrow`. The shell owns padding.
  - `PageHeader` owns the `<h1>`, the `description` line, a `breadcrumb` on every detail and settings page, and the page's `actions`. Actions are bordered (`PageHeaderLink`, `PageHeaderSettingsLink`, `secondary` buttons) at the default size; only create (default) and delete (destructive) stand out. Titles are sentence case (`ui/sentence-case` checks `title` props and `SectionHeading` text; names like Kobo or Steam are allowed), and no two pages share a title.
  - `SectionHeading` for every heading under it: `section` (semibold) or `eyebrow` (small uppercase).
  - Settings pages (`PageContainer size="narrow"`, family included) stack `SettingsSection`s in `SettingsSections`, with no dividers and default-size buttons; `ui/shared-patterns` rejects a settings page without it.
  - `Toolbar` holds the search and filters between `PageHeader` and a list, with `aria-label`led `Select`s, `TogglePill`s or `SegmentedTabs`.
  - `SegmentedTabs` switches between views; with `router.push` it switches between sibling pages.
- **One control per job.** `SegmentedTabs` (a track with a sliding segment) switches views, sibling sections and scope (Mine/Family); `TogglePill` is a light filter chip with a check when on; `Button` is an action. A `Button` or `TogglePill` with `role="tab"` is rejected (`ui/shared-patterns`). `Select` keeps the native picker with a drawn chevron.
- **Page width.** Every page starts at the shell's left edge in one frame: `PageContainer` caps at `max-w-7xl`, and only `size="wide"` (tables, boards, week grids, full-height dashboards) is uncapped. `narrow` and `form` keep that frame and cap the content under the `PageHeader`. `centered` is for pages outside the shell's flow (sign-in, consent, route errors).
- **Stable layout.** Only what the user changed moves.
  - Lists have a deterministic order (a tiebreaker on the sort key) and stable `key`s; an optimistic update sorts like the server.
  - A mutation patches the cached data and never replaces the list with a loading state.
  - Loading states reserve the final size with `Skeleton`; nothing is inserted above existing content after first paint.
- **Surfaces.** `Card`/`SectionCard`/`Card variant="inset"` take spacing from `padding` (`none`/`sm`/`md`), never `p-*` or `rounded-*` classes. `LinkCard` for cards that navigate, with controls in its `actions` footer. Cards have a fill and a soft shadow, no border (inputs keep theirs). A list of single-line items is one `GroupedList` of `GroupedListItem`s, not a stack of cards.
- **States.** `LoadingState`/`ErrorState`/`EmptyState` with `placement` (`page` for a whole page, `inline` inside a card, panel or dialog), never hand-rolled centred paragraphs or text-size classes.
- **Collections.** A list page is a `CollectionToolbar` (search that filters, facet `TogglePill`s, count), a `CollectionGrid` of `ItemCard`s and an `EmptyState` with an icon, one sentence and one primary action. A hand-written grid in a `*ListClient.tsx` is rejected (`ui/shared-patterns`). Adding from a catalogue is a separate control, never the list search.
- **App sections.** An app with several top-level pages (Library and Stats, Backlog and Stats, Inbox and Stats) shows `AppSections`, one `SegmentedTabs` under the title, from the `sections` of its `web/lib/apps.ts` entry. Apps open on their collection; stats are a section, not the front door. Feeds is the exception: one route, per-feed stats inline in Manage feeds ([product/reading](../product/reading.md#books-and-games-own-their-stats-the-today-summary-is-platform)).
- **Stats pages.** A `StatTileGrid` of `StatTile`s, then `ChartCard`s, then `RankedList`s. Charts take axes, grid, tooltip, line and series colours (`seriesColor`) from `lib/chartTheme`, never inline styles or `--color-accent`.
- **Detail pages.** `DetailHeader` holds breadcrumb, artwork, title, facts, one status control, a favourite slot and bordered actions such as Edit. Status with up to five values is `SegmentedTabs`, more is a `Select`. Delete or remove is an entry in the header's overflow menu that opens a `ConfirmDialog`, never a red button on the page.
- **Shared patterns** (`ui/shared-patterns`): `ProgressBar`; `FieldError` for an error under a control (with `aria-describedby`), `Alert tone="danger"` for a form-level one; `RemoveButton` for an icon-only ×; `useCopyFeedback` (`web/hooks/`) for Copy → Copied.
- **One height per row.** Controls sharing a row share a size; Refresh is a `secondary` button at its neighbours' size. `sm` is only for dense rows or tables, never beside default-size controls.
- **Create in `PageHeader` actions, edit in a sheet.** `Dialog` defaults to `side="sheet"`, a bottom sheet on phones with a drag handle. `DialogDescription` goes after `DialogHeader` or wrapped with the title.
- **`ConfirmDialog` before every destructive action**: delete, disconnect, disable, leave, clear.
- **Labels.** `Field`/`Label` for labelled controls; a control without a visible label gets `aria-label` (a placeholder is not a label).
- **Theme tokens only.** Colours, shadows and radii come from `app/globals.css` (`ui/theme-tokens`). No `dark:`. `rounded-full` only for square circles, never a pill.
- **Type and motion.** One system-font stack throughout (`ui/theme-tokens` rejects `font-display`/`font-serif`); headings differ by size and weight only (`PageHeader` bold large title, `SectionHeading`, `StatTile` semibold). Motion uses the `ease-spring`, `duration-press` and `duration-settle` tokens, with plain fades under `motion-reduce`.
- **Values print through `lib/dates.ts` and `lib/format.ts`** (`ui/no-tolocale`): short dates ("11 Nov", year only outside the current one), times without seconds, numbers with at most one decimal, `formatQuantity` (no amount when zero), `pluralize`. No `toLocale*` elsewhere.
- Class overrides go through `cn()`, never a template literal. Pending labels end in `…`, never `...`. A hidden `<input type="file">` may disable `no-restricted-syntax` with a reason.
- **Pinch-zoom is disabled** (the viewport meta in `web/index.html`), which makes 16px fields and 44px targets mandatory.

**Why**

- `cn()` lets a `className` prop reliably override defaults; concatenation loses to Tailwind ordering.
- `LinkCard` keeps controls out of the link. A stretched `absolute inset-0` link with controls floating above it turns every near-miss into a navigation.

### Worked examples

- **Tailwind v4, CSS-first**: there is no JS config file. `app/globals.css` defines RGB-triple variables per scheme via `@theme inline`, plus `@theme` for shadow and radius tokens.
- **Light/dark** keys off `:root[data-theme='dark']`.
  - `lib/theme.ts` stores `auto`/`light`/`dark` in localStorage.
  - `public/theme-init.js` repeats its resolution in `index.html`'s `<head>` to avoid a flash.
  - The toggle is on `/settings`.

### What violating it looked like

- **#1412:** these rules were documented but unchecked, and the code drifted (raw `<input>` in 19 places). The ESLint selectors and the generated catalog fixed it. When adding a rule, say what fails when it's broken; if nothing does, build that check first.
- **#1626:** the regex rules only saw plain-string classNames, so drift moved into `cn()` and template literals. By then there were:
  - 145 `size="sm"` buttons under 44px
  - 13 hand-styled `<h1>` variants
  - classes naming non-existent tokens
  - a progress bar that was a tiny target inside a stretched card link

  The `ui/*` plugin tokenises every class source instead.
