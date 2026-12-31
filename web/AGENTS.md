# web/ — Frontend

React 19 / TypeScript strict / Vite 8 / Vitest. Two frontends share this folder: the legacy browser-rendered shell in `web/` (served by the old api on `tools.xdoubleu.com`) and the React Router framework-mode page server in `platform/web/` that renders each reworked app's `apps/<name>/web/routes` on the server. Run `npm` commands from the repo root (workspaces `web`, `apps/*/web`, `platform/web`) or from `web/`; shared commands are in the root `AGENTS.md`.

## Layout

- `src/` — entry (`main.tsx`), `routes.tsx`, root layout, error/not-found, Sentry/PostHog init for the legacy SPA.
- `app/` — legacy shell pages still rendered in the browser (`auth`, `account`, `oauth/consent`, `user-management`, `apps`); an app whose pages moved to `web/routes/` is redirected there from this router.
- `components/`, `hooks/`, `lib/` — shared UI primitives, hooks and helpers used by both frontends. `lib/apps.ts` is the app registry; `lib/client.ts` is the legacy shell's API client; `lib/swrKeys.ts`, `lib/env.ts`, `lib/cn.ts`.
- `public/` — static files shared with `platform/web` (`theme-init.js`, `time-zone.js`, `push.js`, icons). `scripts/generate-icons.mjs` renders the PNG icons from each app's `web/icon.svg`, copies the SVGs to `public/icons/`, and writes `platform/web/lib/iconVersions.json`; both `web` and `platform/web` dev/build run it. The page server appends that content version to icon URLs so iOS doesn't keep a cached icon.
- `platform/web/` — the page server:
  - `app/routes.ts` builds the routes from `config/pages.json` and the app's `web/routes/`; `app/root.tsx` is the document, CSP and error pages; `app/manifest.ts`, `app/push.ts` and `app/sw.ts` serve the PWA manifest, push endpoints and service worker.
  - `lib/api.server.ts` calls the app API as the visitor; `lib/session.server.ts` forwards and renews cookies without keeping a session of its own; `lib/analytics.server.ts`, `lib/times.ts` and `lib/timeZone.server.ts` hold shared server helpers.
  - `components/` — the shared `AppFrame`, push control and page pieces for server-rendered apps.
- An app's `web/` has `routes/` (`page.tsx` files in the SSR page server, or legacy `pages/` in the browser), `components/`, and `lib/` with its generated `api.d.ts` and API client.

## Data flow

- **Server-rendered app pages** use React Router loaders for reads and form POSTs to actions for writes; state belongs in the URL and native HTML controls come first. A page works without JavaScript. `answered()` maps 401 to sign-in and 403/404 to refusal pages; `apiJson`/`passOn`/`fileOf` cover routes outside the generated OpenAPI client.
- **Legacy SPA pages** still fetch through SWR hooks over `lib/client.ts`; nothing prefetches on a server, so they show loading states until the API answers. Every SWR key goes through `lib/swrKeys.ts` for both hooks and `mutate()`.
- Shared links use `@/components/ui/link` (`Link` takes `href`); routing helpers live in `@/hooks/navigation`. Route params come from `useRouteParams<{ id: string }>()`; a page never receives props.

## Service worker and offline

- `platform/web/app/sw.ts` is the service worker at `/sw.js`: it shows Web Push notifications (`push` event) and clears caches left by old offline pages. It intercepts no fetches, so pages stay server-rendered and work without JavaScript. Push enrolment goes through `/push/*` (`platform/web/app/push.ts`) to the app API (`platform/api/push`).
- Offline page caching and queued writes are postponed for reworked apps; the legacy SPA's `web/lib/offline/` stays only for its old pages and must not gain new features.

## Commands

```bash
npm ci                                  # at the repo root, one lockfile/workspaces
cd web && npm run test:cov:diff         # coverage on lines changed vs origin/main
cd web && npm run generate:ui-catalog   # regenerate components/ui/README.md (lint fails if stale)
rm -f tsconfig.tsbuildinfo              # before npx tsc --noEmit after a lockfile change
make openapi                            # regenerate app api.d.ts from Go routes (needs test DB)
```

## UI rules

- **ESLint rejects raw controls and hand-rolled forms of existing primitives** (`<h1>`, cards, banners…) via `ui/*` rules in `eslint-rules/`. Check [`components/ui/README.md`](components/ui/README.md) first; add a primitive, not a raw element. A new class-pattern check needs a RuleTester case.
- Merge classes with `cn()`; navigating cards use `LinkCard`, with controls in its `actions` footer.
- Pending buttons use a present participle with the typographic `…`, never `...`.
- Tailwind v4 CSS-first (no JS config); dark tokens key off `:root[data-theme='dark']`, owned by `lib/theme.ts` and `public/theme-init.js`.

## kobo-gateway client (`apps/books/web/lib/gatewayClient.ts`)

Talks to the local helper at `https://127.0.0.1:41132` (see `apps/books/kobo-gateway/AGENTS.md`; the CSP's `connect-src` in `platform/api/spa/csp.go` allows it). The browser makes all authenticated API calls and hands the gateway only a sync URL or its update key. Protocol v3 (native Swift/Sparkle) updates itself through Sparkle; older Go gateways are manual-update only.

- Bump `REQUIRED_GATEWAY_VERSION` **only for protocol breaks**; version 3 updates through Sparkle, older Go releases compare against `getKoboGatewayRelease()`.
- Books streams the Kobo Gateway's GitHub release assets through its authenticated API (`/downloads/kobo-gateway.dmg` and `/downloads/kobo-gateway/*`); the image bundles no downloads, and the feed route requires the helper's Pocket ID bearer key.

## OAuth consent (`app/oauth/consent/`)

Drives the old api's embedded OAuth authorization server from the browser (`lib/oauth2as/consentClient.ts`); the pending request's query params are echoed verbatim both ways — don't normalize or default them here.

## Files and tests

- Split TS/TSX files over ~300 lines before adding code (components by UI concern, hooks by data domain).
- Vitest + React Testing Library; `vitest.setup.tsx` mocks `Link` and `@/hooks/navigation` for every web test (a test of either calls `vi.unmock`). A `vi.mock` factory returns `{ default: … }` for a default export; use `vi.hoisted` for values it reads eagerly. ≥80% coverage on changed lines.
