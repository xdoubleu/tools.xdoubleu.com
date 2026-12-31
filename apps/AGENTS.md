# The apps

Each app is its own service in its own container under `apps/<name>/`: a Go program in `cmd/<name>/`, a plain HTTP API in `apps/<name>/api/`, React Router pages in `apps/<name>/web/routes/`, and its own Postgres database and user. The image is built from `platform/web/Dockerfile` target `app` with `APP=<app>`; `make -C apps/<name>` runs that app's targets (shared targets in `mk/app.mk`). The legacy single server in `cmd/api/` still carries the old pages and tools on `tools.xdoubleu.com`; don't add new app code there.

## Map

- `cmd/<name>/` — the app's program: `service.Run` starts the API, page server and health check; its background jobs run in this process.
- `apps/<name>/api/` — plain HTTP API (`inbound/http`), MCP tools (`inbound/mcp`), jobs (`inbound/jobs`), domain/services/outbound under `internal/`, migrations beside them. Layout and boundaries are linted (`make -C apps/<name> lint/api`).
- `apps/<name>/web/` — pages (`routes/`), components and `lib/` (API client and generated `api.d.ts` types). No browser SPA per app.
- `platform/api/` — cross-app services (auth, family, notifications, access, gateway, MCP…); never imports apps.
- `platform/web/` — the shared React Router page server, frame, API client and service worker; holds no app domain.
- `kit/api/` — generic libraries; imports no other tier.
- `gen/`, `*/mocks/`, `apps/*/web/lib/api.d.ts` — generated; read the `.proto`, Go routes or interface.

## Red zones

- **One Postgres container (`api-db-1`) serves every worktree**, each in its own database (`test_<hash of the checkout path>`; an explicit `DB_DSN` wins). Never `docker-compose down` or `make db/reset` without asking: they hit every session. Run tests through `make -C apps/<name> test/api` or `make test*` (it migrates first); a bare `go test` on a fresh database half-creates `global.*` and the next migrate panics, so drop that database and rerun.
- In production each app has its own database and user (`scripts/ensure_service_database.sh`); apps never read another app's tables, and cross-app calls go through the other app's HTTP API with the key `platform/api/access/apps.json` declares.
- **Keys come from one main key.** Each app's database password, gateway key, client secret and app-to-app keys are derived by `scripts/app_keys.sh` from `APPS_KEY` and the app's line in `config/app-keys.json`; a new app needs `cmd/<name>` and a line there. Encryption keys (`*_ENCRYPTION_KEY`) are separate and never derived. Each app verifies `X-Gateway-Key`; it has no sign-in, session or token code.
- New migrations only through `make migration/new app=<name> name=<slug>` (UTC timestamps, never `000NN`).

## Testing

- No DB mocks: integration tests hit real Postgres 17. `make -C apps/<name> test/api` migrates first. Web checks run the app's Vitest tests plus `platform/web/tests` through `make -C apps/<name> test/web`.
- Bug fixes start with a failing test. Commit external input's real bytes as gzipped `testdata/`.
- No Docker in a sandbox: `scripts/sandbox_postgres.sh`.
- A bug closes on production observation or user confirmation, not a green suite.
- Backfill migrations: test against a row built to predate the migration.

## Conventions

- The Go routes are the API contract: generate the OpenAPI description and web types with `make openapi`; a plain HTTP address per thing, GET/POST/PUT/DELETE.
- Pages work without JavaScript: loaders read, native form posts write; an app's pages talk only to its own API.
- Lint config is the repo-root `.golangci.yml`; run `make -C apps/<name> lint/api` and `lint/web`. Split Go files projected over ~300 lines: tests by feature, source by concern.
