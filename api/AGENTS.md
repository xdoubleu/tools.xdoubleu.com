# api/ — Backend

One Go binary serving every app over ConnectRPC. Run `make` from here; `make help` lists the targets.

## Map

- `cmd/api/` — wiring: `apps.go` registers apps (**migrations run in registration order**), adapters bridge platform ports to apps, global migrations.
- `internal/kit/` — generic libraries; imports no other tier.
- `internal/platform/` — cross-app services (auth, family, factory, notifications…); never imports apps.
- `apps/<name>/` — one app per schema; layout and boundaries are linted (`make lint`) → [architecture](../docs/platform/engineering/architecture.md).
- `gen/`, `*/mocks/` — generated; read the `.proto` or the interface.

## Red zones

- **One Postgres container (`api-db-1`) serves every worktree, each in its own database** (`test_<hash of the checkout path>`; an explicit `DB_DSN` wins). Never `docker-compose down` or `make db/reset` without asking: they hit every session. Run tests through `make test*` (it migrates first); a bare `go test` on a fresh database half-creates `global.*` and the next migrate panics, so drop that database and rerun.
- New migrations only through `make migration/new` (UTC timestamps, never `000NN`).
- `ROLE=workers` runs only `StartWorkers()` jobs; the job queue assumes a single replica.

## Testing

- No DB mocks: integration tests hit real Postgres 17. `make test*` migrates first.
- Bug fixes start with a failing test. Commit external input's real bytes as gzipped `testdata/`.
- No Docker in a sandbox: `scripts/sandbox_postgres.sh`.
- A bug closes on production observation or user confirmation, not a green suite.
- Backfill migrations: test against a row built to predate the migration.

## Conventions

- Lint config is the repo-root `.golangci.yml`; run `make lint/fix` last.
- Split Go files projected over ~300 lines: tests by feature, source by concern.
