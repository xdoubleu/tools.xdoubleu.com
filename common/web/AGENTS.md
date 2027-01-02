# common/web — Frontend

React 19 / TypeScript strict / Vite 8 / Vitest. `ui/` (workspace `@tools/ui`) holds the shared React primitives, hooks and client-safe helpers; `server/` is the React Router framework-mode page server (`@tools/platform-web`) that renders each app's `apps/<name>/web/routes` on the server and hydrates them in the browser. `ui/` has no server or route-loader imports; `server/` owns the React Router shell, server-only loaders/session and route-bound page components. Run `npm` commands from the repo root (workspaces `common/web/ui`, `common/web/server`, `apps/*/web`) or from `common/web/ui`; shared commands are in the root `AGENTS.md`.

## Layout

- `ui/app/globals.css` — Tailwind theme and base styles shared with the page server.
- `ui/components/`, `ui/hooks/`, `ui/lib/` — shared UI primitives, hooks and client-safe helpers used by the page server and apps. `lib/env.ts`, `lib/cn.ts`, `lib/dates.ts`, `lib/format.ts`, `lib/forms.ts`, `lib/keepPlace.ts`, `lib/push.ts`, `lib/times.ts`, `lib/today.ts`.
- `ui/public/` — static files shared with `server/` (`theme-init.js`, `time-zone.js`, `offline.js`, `analytics.js`, `offline.html`, `icon.svg`). App icons stay in each app's `web/icon.svg`; `scripts/images/generate_icons.mjs` renders the PNG icons and copies the SVGs into the gitignored `public/icons/` at build/dev time and writes `server/lib/iconVersions.json`. The page server appends that content version to icon URLs so iOS doesn't keep a cached icon.
- `server/` — the page server and hydrated shell:
  - `app/routes.ts` aggregates each app's `apps/<name>/web/routes.ts`; `app/root.tsx` is the document, CSP and error pages; `app/entry.client.tsx` hydrates with `HydratedRouter`; `app/manifest.ts`, `app/push.ts` and `app/sw.ts` serve the PWA manifest, push endpoints and service worker.
  - `lib/api.server.ts` calls the app API as the visitor; `lib/session.server.ts` forwards and renews cookies without keeping a session of its own; `lib/requestUrl.server.ts` normalizes client single-fetch requests; `lib/analytics.server.ts`, `lib/appMeta.ts`, `lib/appRoutes.ts` and `lib/timeZone.server.ts` hold shared server helpers. Client-safe shared helpers live under `ui/lib/`.
  - `components/` — the shared `AppFrame`, `PushControl`, `LiveForm`, `KeepPlaceForm`, `UndoNotice`, `CopyButton` and other page pieces used by the hydrated routes.
- An app's `web/` has `routes.ts` (its route config), `routes/` (page modules in the SSR page server), `components/`, and `lib/` with its generated `api.d.ts` and API client.

## Data flow

- **Server-rendered app pages** use React Router loaders for reads and form POSTs to actions for writes; state belongs in the URL and native HTML controls come first. A page works without JavaScript, and client hydration adds in-place React interactions (`LiveForm`, `useSubmit`, `useFetcher`) where they help. `answered()` maps 401 to sign-in and 403/404 to refusal pages; `apiJson`/`passOn`/`fileOf` cover routes outside the generated OpenAPI client.
- Shared links use `@/components/ui/link` (`Link` takes `href`). Route params come from `useParams()`; a page never receives props.

## Service worker and offline

- `server/app/sw.ts` is the service worker source, built by Serwist to `/sw.js`: it shows Web Push notifications (`push` event) and runs the shared offline shell — visited pages and `/page-assets` are cached with `/offline.html` as the fallback, and a `clear-offline` message empties caches at sign-out. Pages stay server-rendered and work without JavaScript; a small page script registers the worker and shows the offline banner. Push enrolment goes through `/push/*` (`server/app/push.ts`) to the app API (`common/api/push`).

## Commands

```bash
npm ci                                  # at the repo root, one lockfile/workspaces
cd common/web/ui && npm run test:cov:diff         # coverage on lines changed vs origin/main
cd common/web/ui && npm run generate:ui-catalog   # regenerate components/ui/README.md (lint fails if stale)
cd common/web/ui && npm run mobile:audit -- /trains /books   # mobile viewport audit
rm -f tsconfig.tsbuildinfo              # before npx tsc --noEmit after a lockfile change
make openapi                            # regenerate app api.d.ts from Go routes (needs test DB)
```

## UI rules

- **ESLint rejects raw controls and hand-rolled forms of existing primitives** (`<h1>`, cards, banners…) via `ui/*` rules in `scripts/lint/eslint-rules/`. Check [`components/ui/README.md`](ui/components/ui/README.md) first; add a primitive, not a raw element. A new class-pattern check needs a RuleTester case. Custom lint scripts live under root `scripts/`, not in `common/web`.
- Merge classes with `cn()`; navigating cards use `LinkCard`, with controls in its `actions` footer.
- Pending buttons use a present participle with the typographic `…`, never `...`.
- Tailwind v4 CSS-first (no JS config); dark tokens key off `:root[data-theme='dark']`, owned by `public/theme-init.js`.

## kobo-gateway client (`apps/books/web/lib/gatewayClient.ts`)

Talks to the local helper at `https://127.0.0.1:41132` (see `apps/books/kobo-gateway/AGENTS.md`; the CSP's `connect-src` in `server/app/root.tsx` allows it). The browser makes all authenticated API calls and hands the gateway only a sync URL or its update key. Protocol v3 (native Swift/Sparkle) updates itself through Sparkle; older Go gateways are manual-update only.

- Bump `REQUIRED_GATEWAY_VERSION` **only for protocol breaks**; version 3 updates through Sparkle, older Go releases compare against `getKoboGatewayRelease()`.
- Books streams the Kobo Gateway's GitHub release assets through its authenticated API (`/downloads/kobo-gateway.dmg` and `/downloads/kobo-gateway/*`); the image bundles no downloads, and the feed route requires the helper's Pocket ID bearer key.

## Files and tests

- Split TS/TSX files over ~300 lines before adding code (components by UI concern, hooks by data domain).
- Vitest + React Testing Library; `vitest.setup.tsx` mocks `Link` for every web test (a test of it calls `vi.unmock`). A `vi.mock` factory returns `{ default: … }` for a default export; use `vi.hoisted` for values it reads eagerly. ≥80% coverage on changed lines.
