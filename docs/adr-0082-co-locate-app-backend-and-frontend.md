# ADR-0082: Each app's backend and frontend live in one folder; kit / platform / apps tiers on both sides

- Status: Accepted (direction; no app moved yet)
- Issues: T-1171; T-220
- Affects: `api/`, `web/`, `proto/`, `scripts/ci_changes.sh`, `.golangci.yml`, `web/eslint-rules/`, `web/knip.config.ts`, `web/stryker.conf.mjs`, `api/buf.gen*.yaml`, `web/buf.gen.yaml`, `AGENTS.md`
- Builds on: [adr-0046](adr-0046-platform-respike.md) (tiers), [adr-0079](adr-0079-one-board-spa-for-hosted-and-local.md) (board build)
- Supersedes in part: [adr-0046](adr-0046-platform-respike.md) "No module federation" rationale (self-hosting, dropped by [adr-0056](adr-0056-components-not-a-self-hostable-platform.md)); its conclusion stands

## Context

An app is spread over `api/apps/<name>`, `proto/<name>`, `web/app/<name>`, `web/components/<name>`, `web/hooks/use<Name>.ts` and `web/lib/<name>`. A change touches four trees, and nothing stops web code importing across apps because the web has no tiers. This ADR restructures only: nothing is replaced or extracted.

## Decision

- **One folder per app:** `apps/<name>/{api,web,proto}` at the repo root.
  - `api/`: today's `api/apps/<name>` (models, repositories, services, jobs, migrations, `pkg/`).
  - `web/`: `pages/` (route files), `components/`, `hooks/`, `lib/`, and the app's registry entry (`app.ts`, collected into `lib/apps.ts`).
  - `proto/`: `<name>/v1/*.proto`, a module in one buf workspace, so file paths and package names (`books.v1`) stay.
- **Composition stays at build time:** one Go binary, one Vite bundle, route-level code splitting (pages are already `lazy`). No runtime module federation, which keeps adr-0046's conclusion.
- **Tiers on both sides**, adr-0046's rule: `kit` imports nothing, `platform` imports only `kit`, `apps` import both, nothing imports an app but the wiring (`cmd/api`, `web/src`).

  | Tier | Go | Web |
  | --- | --- | --- |
  | `kit` | `internal/kit` | ui primitives, `cn`, dates, format, logger |
  | `platform` | identity, account, family, notifications, auth/OAuth, MCP, observability, mailer | Connect client, SWR provider, offline outbox, account/family/settings/auth pages, `shell` |
  | `apps/<name>` | one slice per app | one slice per app |

  `shell` (AppShell, Sidebar, PhoneTabBar, AccountMenu; [adr-0050](adr-0050-global-navigation-model.md)) is chrome inside `platform/web`. Only cross-app code is platform:
  - the factory is not platform: it stays in this repo (Wardkeep is dropped) and is `apps/factory`, and the board entry keeps importing it;
  - `home` (Today) is not platform: it reads other apps' RPCs, as taste does, so it is `apps/home`;
  - monitoring and user-management are admin pages of `platform/web`.
- **Apps do not import each other's web code.** Code two apps share moves up to `platform`, or to `apps/internal` on the Go side as today.
- **Generated code stays central** (`api/gen`, `web/lib/gen`): buf `clean: true` owns those trees, and nobody reads them.

## Module boundaries this forces

- **Go:** a package cannot live outside its module, and `internal/` hides a tree from siblings. `go.mod` therefore moves from `api/` to the repo root, the module path `tools.xdoubleu.com` is unchanged, `wardkeep`, `wardcase`, `factory-runner` and `kobo-gateway` stay nested modules, and `internal/kit` and `internal/platform` become plain `kit/api` and `platform/api` directories. depguard (already tier-based) replaces `internal` as the guard.
- **Node:** a file outside `web/` resolves `react` from the wrong `node_modules`. `package.json` and `node_modules` move to the repo root; `web/` keeps the shell entry (`index.html`, `src`, `board`, `public`, Vite configs) with `@` aliasing tier roots and Vite `server.fs.allow` widened.
- **Routes:** `web/src/routes.tsx` globs `apps/*/web/pages/**/page.tsx` instead of `../app/**`; `routePath` takes the app name from the folder.
- **Embed:** the api embeds the same `web/dist`, and the board build ([adr-0079](adr-0079-one-board-spa-for-hosted-and-local.md)) still writes `wardkeep/ui/dist`; only the aliases in `vite.board.config.ts` change.
- **buf:** one `buf.yaml` workspace lists a module per `apps/*/proto` (plus shared protos such as `access`, `auth`, `family`, which move to `platform/proto`); both `buf.gen*.yaml` keep their `out:` dirs.

## Migration

- Step 0 (no app moves; sliced as 0a Go root, 0b Node root and web tiers, 0c buf workspace): the module roots, tier directory renames, aliases and the path updates below.
- Then one app per PR, only when it has no open task (check the board first; feeds, books and games have work in flight and go last), smallest first: polls, trains, then the rest.
- Every PR updates, for the paths it moves: `scripts/ci_changes.sh` filters, `.golangci.yml` depguard, `web/eslint-rules` and `eslint.config.mjs` tier boundaries, `knip.config.ts` entries, `stryker.conf.mjs` globs, diff coverage and `make test` package lists, `buf.gen` and `proto/check`, and `AGENTS.md`.
- Steps are mechanical (`git mv`, import rewrite); an app move changes no behaviour and no import path outside it.

## Alternatives considered

- **`api/apps/<name>/web`:** no Go move, but still needs a common node root and puts frontend under `api/`.
- **A Go module per app:** `internal` becomes unimportable and adr-0046 already rejected one per app.
- **Module federation or a package per app:** runtime and versioning cost for one consumer ([adr-0056](adr-0056-components-not-a-self-hostable-platform.md)).
- **Only add web tiers, no co-location:** fixes the import rule but not the four-tree edit.

## Consequences

- Step 0 is a large mechanical diff and conflicts with in-flight branches; land it when the board is quiet.
- Path-keyed tooling (CI filters, Stryker, knip, coverage) is wrong until updated in the same PR as the move.
- Losing `internal/` visibility makes the lint rules the only tier guard.

## Revisit when

An app needs to deploy or version on its own, or step 0 proves the shared node root unworkable.
