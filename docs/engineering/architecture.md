# Architecture

How the repo, binary and apps are put together.

## Serve a Vite + React Router SPA from the api, with no Node service

**Why.** The app was already client-rendered: data flows through SWR, IndexedDB, the
outbox and a service worker. Next.js added a second runtime (~170 MB steady),
the web-then-api deploy order and its skew workarounds, per-request rendering
for the CSP nonce, extra server renders for offline page saves, and a
`next build` of ~3 minutes in a ~5-minute PR run. Static export didn't fit: 23
pages sit under dynamic routes whose IDs are known only at runtime.

- **`web/` is a Vite SPA** with React Router (data router, lazy page modules
  from `app/**/page.tsx`) and Vitest. Pages render their client components;
  nothing prefetches on a server.
- **The api serves the build** (`api/internal/platform/spa`, enabled by `WEB_DIR`).
  It sits in front of the API handler and leaves `/api/*`, `/.well-known/*`,
  `/health`, `/metrics` and custom domains to it. Everything else is a static
  file or the HTML shell. It lives outside the api's rate limiter, so the
  precache of ~180 files can't trip it.
- **The api is the single root service** in kamal-proxy (`ssl`, no
  `path_prefix`); `kamal_proxy_shim.go` still strips `/api`. The web build is a stage of `api/Dockerfile`, with the
  kobo-gateway downloads in `public/downloads/`. There is no deploy order.
- **Server pieces moved to Go:** `/env.js` (replaces `window.__ENV__`
  injection), `/sw.js` with the `OFFLINE_DISABLED` kill switch, `/release`,
  `POST /logs` (log relay), `POST /web-vitals` (removed 2026-12: PostHog owns web vitals, [engineering/observability](observability.md#posthog-cloud-eu-for-product-analytics--session-replay-no-consent-gate);
  the `web_vitals_seconds` histogram went with it), share-page `<title>`/noindex
  injection, and a static CSP (no nonce; PostHog's assets host is the only
  script host). The OAuth consent screen calls `/oauth2/authorize` with
  `Accept: application/json` and navigates to the returned `location`.
- **`/metrics` needs a bearer token** (`OBSERVABILITY_INGEST_SECRET`) because
  the api is now publicly reachable; Prometheus sends it. The `web` scrape job
  and `TargetMissing` for it are gone. `/api/observability/logs` is removed.
- **Offline:** the worker precaches the shell and every hashed file (the build
  lists them in `/sw.js`) and serves the shell for any navigation. Saved pages
  and the reader-chunk warmup are gone; data still comes from the persisted
  SWR cache and the outbox ([engineering/web](web.md#offline-reads-via-a-hand-written-service-worker-and-a-persisted-swr-cache)).
- **Sentry:** `@sentry/react` with the Vite plugin's source-map upload; the
  `/sentry-tunnel` route is dropped (`*.sentry.io` is in `connect-src`).

**Rejected.**

- **Next.js static export** — dynamic routes with runtime-only IDs.
- **React Router framework mode (`ssr: false`)** — a build toolchain for
  route conventions the glob already gives, plus a prerendered shell we don't
  need.
- **Keep Node for the server pieces** — the point was removing the runtime.

## One image, deployed with Kamal; app migrations are isolated

**Why.** Production is one Hetzner CX23 (4 GB RAM, 2 vCPU; about 2.5 GB available at the 7-day minimum). Server-specific deploy config lives beside the code. One broken app migration used to panic boot and take the IdP, MCP and the factory down with it.

- **Production stays on Kamal.** Kubernetes and Argo CD are not justified for one small VPS.
- **Identity is always on.** The api always owns users, roles, app grants, family, agent accounts and the MCP authorization server.
- **The platform serves the owner's other repos from here.** A repo joins by being registered on the board and in monitoring's per-repo config, not by importing platform code. Each application keeps its own sign-in.
- **Code tiers in `api/`:** `internal/kit` (domain-free toolkit), `internal/platform` (identity, IdP, MCP, observability, factory) and `apps/`, with `apps/internal` for code that only apps share. `kit` imports no other tier, `platform` imports only `kit`, `apps` import both, and `cmd/api` wires them. An import lint enforces this.
- **A failing app migration disables that app, and boot continues.** Global and platform migrations stay fatal. A disabled app answers 503, starts no jobs and registers no MCP tools. `/health` reports degraded and names the app, and an `app_migration_failed{app}` gauge alerts. Apps that depend on it are disabled too, based on the dependencies declared at registration.
- **One SPA build**, no module federation.

**Rejected.**

- **Kubernetes in production**: the cluster's own footprint eats the box, for one operator.
- **A second Kamal service for the platform tier**: Kamal already swaps containers without downtime, and migration isolation covers the blast radius.
- **A repo or module per app**: versioning and release overhead with one consumer.
- **Module federation**: the SPA ships as one build.

## Reusable components, not a self-hostable platform

**Why.** [engineering/architecture](architecture.md#one-image-deployed-with-kamal-app-migrations-are-isolated) aimed for anyone to self-host the apps: a Compose file, a Helm chart, an "enabled apps" switch and a private infra repo. The owner changed course. tools.xdoubleu.com is the owner's own AI-native platform: the apps the owner needs, where anyone with the right grants asks their agent to add one. It is a proof of concept. What others should be able to take are the components it is built from, each usable alone and swappable here, ideally as inspiration for existing ADEs and harnesses.

- **No self-host packaging** of the platform: no Compose file, chart or app switch for others. Server config stays beside the code. [engineering/architecture](architecture.md#one-image-deployed-with-kamal-app-migrations-are-isolated)'s code tiers, migration isolation and Kamal deploy stay.
- **A component** is useful without this platform, has one small contract (a CLI, a Go API, a protocol or a file format), holds no app domain and never imports the monorepo. The monorepo consumes it as an outsider would.
- **One repo per component**, under `github.com/xdoubleu/<name>`, licensed **Apache-2.0**. The platform repo stays GPL-3.0. Modules still inside the monorepo keep their `tools.xdoubleu.com/...` path until they move.
- **When to extract:** large components once their contract is stable; small helpers only with a second consumer (a `sentrytools` module was folded back for lack of one).
- **Hexagonal apps:** Connect handlers and MCP tools are two presentation adapters over the same app services, with no logic of their own. MCP-from-Connect is therefore not a component.
- **Layers:**
  - The factory becomes a standalone local app that owns the board and jobs. An optional server syncs it and allows remote control; tools.xdoubleu.com runs one. It is the layer an ADE such as Orca replaces, and gains a chat ([engineering/wardcase](wardcase.md#wardcase-serves-interactive-sessions-over-acp-and-allows-every-permission)).
  - wardcase never depends on the factory. The factory uses wardcase's Go API, and an ADE uses its CLI, also as an ACP agent ([engineering/wardcase](wardcase.md#wardcase-serves-interactive-sessions-over-acp-and-allows-every-permission)).
  - wardcase owns isolation: every session it starts runs in its own worktree or clone, so sessions never collide. When the harness exits, it reports work left in that worktree.
- **Skills are generic.** No skill is specific to this repo. Each reads repo specifics (commands, labels, MCP tools) from a config file and lives in the owner's marketplace. The doc-budget check moves there as well. `ready-issues-sweep` and `subissue-sweep` retire with the GitHub-issue mode.

| Candidate | Decision |
|---|---|
| wardcase | extract |
| factory (board, runner, optional server) | extract as a standalone app (T-345); the core is the in-monorepo module `wardkeep/` ([engineering/factory](factory.md#wardkeep-is-the-factory-core-a-module-the-api-imports)) |
| diff-coverage, marketplace skills | already external |
| agent identity (OAuth 2.1 AS, agent accounts, delegation, grants) | extract after decoupling from the users model and factory protos |
| selfupdate | keep until a second consumer |
| MCP tools over Connect, observability tools, kit helpers, web offline layer, kobo-gateway | keep |

**Rejected.**

- **Keep the self-hostable platform** — a Compose file, chart and app switch for others; dropped for a proof of concept.
- **A repo or module per app** — versioning and release overhead with one consumer.

## Each app's backend and frontend live in one folder; kit / platform / apps tiers on both sides

**Why.** An app is spread over `api/apps/<name>`, `proto/<name>`, `web/app/<name>`, `web/components/<name>`, `web/hooks/use<Name>.ts` and `web/lib/<name>`. A change touches four trees, and nothing stops web code importing across apps because the web has no tiers. This ADR restructures only: nothing is replaced or extracted.

- **One folder per app:** `apps/<name>/{api,web,proto}` at the repo root.
  - `api/`: today's `api/apps/<name>` (models, repositories, services, jobs, migrations, `pkg/`).
  - `web/`: `pages/` (route files), `components/`, `hooks/`, `lib/`, and the app's registry entry (`app.ts`, collected into `lib/apps.ts`).
  - `proto/`: `<name>/v1/*.proto`, a module in one buf workspace, so file paths and package names (`books.v1`) stay.
- **Composition stays at build time:** one Go binary, one Vite bundle, route-level code splitting (pages are already `lazy`). No runtime module federation, which keeps [engineering/architecture](architecture.md#one-image-deployed-with-kamal-app-migrations-are-isolated)'s conclusion.
- **Tiers on both sides**, [engineering/architecture](architecture.md#one-image-deployed-with-kamal-app-migrations-are-isolated)'s rule: `kit` imports nothing, `platform` imports only `kit`, `apps` import both, nothing imports an app but the wiring (`cmd/api`, `web/src`).

  | Tier | Go | Web |
  | --- | --- | --- |
  | `kit` | `internal/kit` | ui primitives, `cn`, dates, format, logger |
  | `platform` | identity, account, family, notifications, auth/OAuth, MCP, observability, mailer | Connect client, SWR provider, offline outbox, account/family/settings/auth pages, `shell` |
  | `apps/<name>` | one slice per app | one slice per app |

  `shell` (AppShell, Sidebar, PhoneTabBar, AccountMenu; [product/shell](../product/shell.md#one-global-navigation-sidebar-on-wide-screens-and-a-tab-bar-on-phones)) is chrome inside `platform/web`. Only cross-app code is platform:
  - the factory is not platform: it stays in this repo (Wardkeep is dropped) and is `apps/factory`, and the board entry keeps importing it;
  - `home` (Today) is not platform: it reads other apps' RPCs, as taste does, so it is `apps/home`;
  - monitoring and user-management are admin pages of `platform/web`.
- **Apps do not import each other's web code.** Code two apps share moves up to `platform`, or to `apps/internal` on the Go side as today.
- **Generated code stays central** (`api/gen`, `web/lib/gen`): buf `clean: true` owns those trees, and nobody reads them.

### Module boundaries this forces

- **Go:** a package cannot live outside its module, and `internal/` hides a tree from siblings. `go.mod` therefore moves from `api/` to the repo root, the module path `tools.xdoubleu.com` is unchanged, `wardkeep`, `wardcase`, `factory-runner` and `kobo-gateway` stay nested modules, and `internal/kit` and `internal/platform` become plain `kit/api` and `platform/api` directories. depguard (already tier-based) replaces `internal` as the guard.
- **Node:** a file outside `web/` resolves `react` from the wrong `node_modules`. `package.json` and `node_modules` move to the repo root; `web/` keeps the shell entry (`index.html`, `src`, `board`, `public`, Vite configs) with `@` aliasing tier roots and Vite `server.fs.allow` widened.
- **Routes:** `web/src/routes.tsx` globs `apps/*/web/pages/**/page.tsx` instead of `../app/**`; `routePath` takes the app name from the folder.
- **Embed:** the api embeds the same `web/dist`, and the board build ([engineering/factory](factory.md#one-factory-in-the-api-one-wardcase-no-local-app-no-ade)) still writes `wardkeep/ui/dist`; only the aliases in `vite.board.config.ts` change.
- **buf:** one `buf.yaml` workspace lists a module per `apps/*/proto` (plus shared protos such as `access`, `auth`, `family`, which move to `platform/proto`); both `buf.gen*.yaml` keep their `out:` dirs.

### Migration

- Step 0 (no app moves; sliced as 0a Go root, 0b Node root and web tiers, 0c buf workspace): the module roots, tier directory renames, aliases and the path updates below.
- Then one app per PR, only when it has no open task (check the board first; feeds, books and games have work in flight and go last), smallest first: polls, trains, then the rest.
- Every PR updates, for the paths it moves: `scripts/ci_changes.sh` filters, `.golangci.yml` depguard, `web/eslint-rules` and `eslint.config.mjs` tier boundaries, `knip.config.ts` entries, `stryker.conf.mjs` globs, diff coverage and `make test` package lists, `buf.gen` and `proto/check`, and `AGENTS.md`.
- Steps are mechanical (`git mv`, import rewrite); an app move changes no behaviour and no import path outside it.

**Rejected.**

- **`api/apps/<name>/web`:** no Go move, but still needs a common node root and puts frontend under `api/`.
- **A Go module per app:** `internal` becomes unimportable and [engineering/architecture](architecture.md#one-image-deployed-with-kamal-app-migrations-are-isolated) already rejected one per app.
- **Module federation or a package per app:** runtime and versioning cost for one consumer ([engineering/architecture](architecture.md#reusable-components-not-a-self-hostable-platform)).
- **Only add web tiers, no co-location:** fixes the import rule but not the four-tree edit.

## Cross-schema SQL runs downstream only, as reads and foreign keys

**Why.** Each app owns a Postgres schema. mealplans and shoppinglist nevertheless read
the recipes and mealplans schemas in raw SQL and hold foreign keys into them
(`mealplans/internal/repositories/plans.go`, `shoppinglist/internal/repositories/`,
`shoppinglist/migrations/00001`, `00002`). One line in `api/AGENTS.md` was the
only record, and nothing stopped a new app from copying the pattern in either
direction.

Raw SQL may name another app's schema only along

```
recipes ← mealplans ← shoppinglist
```

- A downstream app may `SELECT`/`JOIN` an upstream table and `REFERENCES` it.
  Upstream never names downstream; apps off this chain never name each other's
  schemas.
- Everything else crosses through exported app methods
  ([product/reading](../product/reading.md#books-and-games-own-their-stats-the-today-summary-is-platform)): dashboard,
  taste and learningpaths read books, feeds and the rest that way, and
  learningpaths deliberately has no foreign key.
- Writes into another app's schema are limited to two exceptions:
  - shoppinglist's `SetItemExcluded` sets
    `mealplans.plan_meals.exclude_from_shopping_list`.
  - `mealplans/migrations/00001` adopts the plan tables that began in recipes.
- `make lint/cross-schema` enforces this on non-test Go and SQL. Test files are
  exempt: they seed fixtures across schemas. A new edge or write exception
  means editing the script and this section together.

**Rejected.**

- **Exported methods for every cross read.** The shopping export joins
  `plan_meals`, `recipes` and `ingredients` in one query; going through app
  methods would mean round trips or duplicated aggregation for no ownership
  gain.
- **Drop the foreign keys.** `custom_items.plan_id` cascades on plan delete;
  without the key shoppinglist would have to clean up itself.
- **One shared schema.** Loses per-app ownership of migrations and tables.

## One request budget under the server's WriteTimeout

**Why.** The api's `http.Server` `WriteTimeout` (10s) is set when a request's headers
are read. A response written after it never arrives: the connection closes,
the metrics record the handler's status, and nothing is logged or sent to
Sentry. kamal-proxy's `proxy.response_timeout` (Kamal's 30s default) sits
outside it and never fires first. Kobo library syncs were cut this way when
the upstream store call alone took its 10s timeout.

`httptools.Budget` gives every request a context deadline of
`RequestBudget` (8s), `WriteSlack` below `WriteTimeout`, so a handler that
runs out still writes its error, and logs the overrun.

- Routes that legitimately take longer are listed in `isLongRequest`
  (`api/cmd/api/routes.go`): they get `LongRequestBudget` and a write
  deadline moved to match via `http.ResponseController`.
- WebSocket upgrades are exempt: hijacking clears the connection's deadlines.
- A request-path call that must leave the handler time to answer times out at
  `UpstreamTimeout`; work that can't fit the budget runs as a job.
- `request_budget_test.go` fails if the budgets stop fitting `WriteTimeout` or
  `proxy.response_timeout`.

**Rejected.**

- **Raise `WriteTimeout`** — every handler would then hang on a stalled
  dependency for longer, and the cut would still be silent.
- **`http.TimeoutHandler`** — buffers the whole response and breaks
  `Flush`/`Hijack`.

## Hexagonal apps

Each app separates adapters (transport) from services (rules) from storage.

- **Layout:** adapters live in `apps/<app>/connect`, `apps/<app>/mcp` and `apps/<app>/http`. The root package keeps only wiring (`app.go`, routes) and the exported cross-app API.
- **Rules in services:** adapters keep only the `mcptools` gates, DTO mapping and error mapping.
- **Ports:** each service depends on interfaces declared in its own `services` package; repositories and outbound clients implement them. Domain errors a handler maps are re-exported from `services`.
- **Services import no** `connectrpc.com/connect`, `tools.xdoubleu.com/gen`, `pgx` or `net/http`.
- **Cross-app calls** go through a port the consumer declares, using domain types, never generated protos.
- **Enforcement:** two depguard rules in `.golangci.yml` cover every app by glob, so a new app is checked from its first commit: `hexagonal-adapters` (`apps/*/{connect,mcp,http}`: no pgx or `kit/database/postgres`) and `hexagonal-services` (`apps/*/internal/services`: no transport imports). depguard cannot glob an import path, so `make lint/hexagonal` (`api/scripts/check_hexagonal.sh`) bans `internal/repositories` in adapters and in the root package outside `app.go`, and any `connect` import in `mcp/` packages. The factory (`platform/factory`) has its own pair of rules plus `factory-core`: its core (`wardkeep/`) imports only itself and wardcase, and its store lives in the api; `agentaccounts`, GitHub, Slack and auth reach them through ports that the root package adapts.
- **MCP tools** are adapters like the Connect handlers: they call services and map to DTOs through the app's `internal/protomap`, never the Connect handler.
- **Reference app:** `api/apps/shoppinglist`.

## Never select a wide TEXT column in a list query

- Enforced by: review; `make lint/scalar-subqueries` and `make test/reads` for scalar subqueries
- Issues: #1027

**Rule**

**Never put a wide TEXT column in a list query's column list.** Multi-row reads
and `RETURNING` clauses select `<col> IS NOT NULL AND <col> <> ''` as a boolean;
only a dedicated single-row read selects the column. A query whose result is
discarded (e.g. a job that only needs which rows exist) selects ids only.

### Rule: a scalar subquery returns at most one row

`(SELECT col FROM t WHERE ...)` used as a value fails with SQLSTATE 21000 as
soon as two rows match. It must aggregate, end in `LIMIT 1`, or filter on a
unique key of its table; a table that holds one row by design carries
`-- single-row` in the subquery. `make lint/scalar-subqueries` checks this
against the migrations' primary keys and unique indexes. Reviewers also check
that a new link table or relation adds its fan-out rows to the messy seed
(`api/internal/platform/factory/messyseed`), which `make test/reads` reads
through every RPC, MCP tool and job; it fails on any error.

**Why**

Every byte returned costs egress on every request. That's also why
`get_usage_stats` reports response bytes, not just request counts.

### Worked examples

- `feeds`' `itemColumns`/`itemListColumns` — `apps/feeds/internal/repositories/items.go`
- `books`' `bookColumns` — `apps/books/internal/repositories/books_scan.go`

### What violating it looked like

Listing `feeds.items.content_html` exhausted the monthly egress quota and took
the site down (#1027); nothing could say which endpoint was responsible.

A board lookup by PR URL returned a row per linked task once one PR linked
several, and every board read failed until `LIMIT 1` was added; the tests only
ever linked one task per PR.

### Related: allowed cross-schema read direction

Raw SQL crosses schemas only downstream, as reads and foreign keys:
`recipes ← mealplans ← shoppinglist` → [engineering/architecture](architecture.md#cross-schema-sql-runs-downstream-only-as-reads-and-foreign-keys).
Grep downstream repositories before changing an upstream schema.
