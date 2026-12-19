# api/ — Backend

Run all `make` commands from this directory. Shared commands are in the root `AGENTS.md`; the extra ones:

```bash
make test/v | make test/race
make test/cov/diff                 # coverage on lines changed vs origin/main (heuristic, see Testing)
make test/cov/per-pkg              # per-package coverage, merged
make lint/pkg PKG=apps/recipes     # lint one package
make lint/fix/pkg PKG=apps/recipes # auto-fix one package
make lint/golines                  # fails if golines would rewrite anything (CI runs it)
make migration/new app=<app> name=<name>  # app=<name>|platform/<name>|global
make lint/migrations               # duplicate version, or a new migration that isn't timestamp-versioned
make lint/kamal-secrets            # deploy-secret lists agree
make lint/cross-schema             # SQL schema direction, [engineering/architecture](../docs/engineering/architecture.md#cross-schema-sql-runs-downstream-only-as-reads-and-foreign-keys)
make lint/proto-local-versions     # local plugin pins match buf.gen.yaml's `remote:` pins
make db/migrate                    # apply migrations (make test* run it first)
make db/reset                      # recreate the Postgres volume — shared by every worktree, see Testing
```

## Architecture

- `NewApps` (`cmd/api/apps.go`) registration order: `books` before `games` (games' last migration drops `backlog` after books adopted its tables); `trains`/`learningpaths`/`movies`, then `taste` (reads apps; `showsmigrations` fill `podcasts`).
- `main.go` wraps the pgx pool in `postgres.NewSpanDB` (tracing); migrations use the raw pool. Platform handlers (`internal/platform/obs`, `account`) each have `Deps`/`Register`.
- `ApplyMigrations` takes a Postgres advisory lock (replicas never race), runs global migrations (`cmd/api/migrations/`), then each app's.
- `ApplyMigrationsFromFS` (`internal/app/base.go`) runs goose with `WithAllowMissing()`, so out-of-order merges heal.

Per-app layout (`apps/<name>/`; see [hexagonal-apps](../docs/engineering/architecture.md#hexagonal-apps)):

```
app.go         # embeds app.Base; books/games route test seeding through a test-only TestSeeds handle
routes.go      # ConnectRPC handler behind the AppAccess gate
connect/       # Connect adapter (plus optional mcp/, http/)
internal/{dtos,models,repositories,services,jobs,mocks}/
migrations/    # Goose SQL, own schema only
```

### Auth (`internal/platform/auth`)

First-party: HS256 JWT access tokens, opaque rotating refresh tokens, TOTP 2FA + recovery codes, passkeys → [engineering/auth](../docs/engineering/auth.md#replace-supabase-gotrue-with-first-party-auth-in-api).

- A per-token TTL cache (`AUTH_CACHE_TTL`, default 60s, `0` disables) fronts every resolution — **role/app-access changes lag up to the TTL**.
- SignOut/UpdatePassword/VerifyMFA/UnenrollTOTP evict the token. **Admin `SetRole`/`SetAppAccess` must call `InvalidateUserCache()`.**
- `enrichUser` overlays DB `Role`/`AppAccess`; **a DB failure is returned, never swallowed** — the unenriched user would be cached as "no access".
- `constants.AuthChannelContextKey` is `browser` (cookies) or `mcp` (bearer), same `models.User`; missing is not a browser.
- Passkeys (`passkeys.go`) sit beside the password. RP ID and origin come from `WEB_URL`. Adding or removing one needs a sign-in under 5 minutes old (`auth_time`).
- `ResolveToken` verifies session JWTs locally, then falls back to an injected `OAuth2TokenResolver` for `oauth2as` tokens → [engineering/auth](../docs/engineering/auth.md#embed-the-mcp-authorization-server-in-the-api-and-grant-offline_access-server-side).

### Shared packages (`internal/`)

- **`app`** — `Base`, `HTTPError`, `ScrubInternalErrors` (every `New*ServiceHandler` call must pass it). Unawaited request work uses `Base.Background.Go`.
- **`connecttools`** — `MapError`: DB/`HTTPError` errors → Connect codes.
- **`sentrytools`** — Sentry hub middleware, `GoRoutineWrapper`, slog→Sentry `Init`/`LogHandler`.
- **`platform/family`** — the one sharing model; a user with no row is an implicit family-of-one (`EnsureFamily`). `InviteByEmail` requires a registered invitee and emails off the request path. **Leaving cannot un-merge family-scoped data** → [product/sharing](../docs/product/sharing.md#one-family-concept-replaces-per-app-sharing-and-standalone-contacts).
- **`crypto`** — AES-256-GCM `Sealer` for OAuth tokens.
- **`mailer`** — Resend HTTP client; `Send`/`SendTo` return `ErrNotConfigured` when unset.
- **`github`, `sentryapi`** — read-only observability clients; config from `global.oauth_connections` per call; return `ErrNotConfigured`/`ErrNotConnected` instead of failing.
- **`platform/oauthconn`** — token refresh + single-use CSRF `StateStore`. A `NULL` `config` means "connected, not configured".
- **`observability`** — `TrackedJob` (→ `global.job_runs`, `job_duration_seconds`; cancels a run's ctx after `DefaultRunDeadline` unless the job implements `Deadlined`, so honour ctx), `ObserveJobPhase`, `UsageRecorder` (→ `global.usage_daily`; `countingResponseWriter` in `cmd/api/usage_middleware.go` **must forward `Flush`/`Hijack`** or WebSocket upgrades break), and the cross-app jobs: weekly digest (feed sections only, each gated by `global.notification_settings`), transaction-latency snapshot, issue-signal collector (Prometheus gauges; Sentry via `sentryapi`). Never imports `apps/*` — `main.go` adapters bridge. Alerting is Prometheus rules + Alertmanager → [engineering/observability](../docs/engineering/observability.md#prometheus-and-alertmanager-own-metrics-and-alerting), [product/shell](../docs/product/shell.md#send-the-weekly-digest-as-two-emails-not-one), [engineering/ci-and-deploy](../docs/engineering/ci-and-deploy.md#check-for-new-ubuntu-releases-with-a-local-systemd-timer-not-an-api-job).
- **`notifications`** — email-only: `EnqueueEmail` (fixed recipient), `EnqueueTo` (arbitrary).
- **`repositories`** — shared repos over the `global` schema.
- **`safedial`** — `Client(timeout, maxRedirects, allowPrivate)` blocks non-public IPs at dial time (survives redirects and DNS rebinding); `allowPrivate` is on outside prod. `webfetch` (user-supplied URLs) also dials through it.
- **`httpclient`** — retrying client behind github, sentryapi, hardcover, unicat, steam; `SetBackoffBase` speeds up tests.
- **`mcptools`** — `RequireAppAccess`, `AddReadTool`/`AddWriteTool`, `Unwrap`/`Result`, `KeepRequestDeadline`/`BoundToolCalls`/`LogSlowRequests` (tool calls keep their deadline, feed `mcp_tool_duration_seconds`).
- **`testhelper`** — `ConnectTestDB`, `NewTestConfig`, `BuildMux`, `CreateRequestTester`.
- Job queue: `internal/kit/threading` + `internal/platform/jobqueue`. Single replica only.
- **factory chat** — `ChatService` RPCs plus per-chat `wstools` sockets (`factory/http/chats_ws.go`): browser `/ws?after=<seq>` replays then streams, runner `/runner` takes its device token; both `isLongRequest`.
- **`apps/internal/`** — app-only shared packages: `consumption` (`ListConsumption`/`Find*`/`Want*`), `progressws`/`progresshistory` (job-progress topics, carry-forward reads).

### Apps — non-obvious rules

- **books** — any byte change to the KEPUB pipeline files (list in `converter_version_check_test.go`), comments included, requires bumping `currentKEPUBConverterVersion`, which re-converts every book. A trigger pins `read` books at 100%.
- **feeds** — queries exclude `expired_at` items.
- **mealplans/shoppinglist/recipes** — family-scoped by `family_id`; shoppinglist stores stay per-user.
- **home** — `internal/platform/home` serves the signed-in Today summary (`home.v1`, `/home`), one block per app the caller can use. It declares a port per block and imports no app package: the adapters live in `cmd/api/home_adapters.go`. Per-block filtering by app access is the only gate → [product/reading](../docs/product/reading.md#books-and-games-own-their-stats-the-today-summary-is-platform).
- **trains** → [engineering/integrations](../docs/engineering/integrations.md#back-trains-with-the-irail-api-instead-of-our-own-gtfs-pipeline):
  - Everything goes through `pkg/irail` (rate-limited, 429 retried once, 20 s cache); handlers never call iRail directly.
  - **Keep a whole-train cancellation (`cancelled`) distinct from a skipped stop (`skipped`)** — conflating them fakes cancellations.
  - Station ids are 9-digit UIC codes; a `journey_id` carries the iRail vehicle id, never a stored row id.
- **learningpaths** → [product/agents](../docs/product/agents.md#mcp-write-tools-are-opt-in-per-app-behind-a-write-grant):
  - Scoped by `user_id`; another user's path reads as not-found.
  - Proto nests `LearningPath{modules{items}}`; Create/Update replace the whole tree; `RecordItemProgress` is the single-item exception.
  - MCP write tools are gated by `RequireAppAccess` and scope via context, never an argument. Authoring guidance lives in tool descriptions and `mcp/guide.go`.
  - Todoist: per-user `learningpaths.oauth_connections` (PK `user_id, provider`), separate from admin `global.oauth_connections`; `learningpaths/internal/todoist` is create+delete, idempotent — only the active module's items are tasks.
  - Linked books/feed items resolve through exported `Books`/`Feeds` methods, never their internals.

### Database

- Migrations: `apps/<name>/migrations/`; `global` schema in `cmd/api/migrations/`. **New files are UTC-timestamp versioned, via `make migration/new`** (never `000NN`); run `make lint/sql lint/migrations` before the gate.
- **No wide TEXT column in list queries or `RETURNING`** — select `<col> IS NOT NULL AND <col> <> ''`; only single-row reads fetch it → [engineering/architecture](../docs/engineering/architecture.md#never-select-a-wide-text-column-in-a-list-query).
- Cross-schema SQL: `recipes ← mealplans ← shoppinglist` only → [engineering/architecture](../docs/engineering/architecture.md#cross-schema-sql-runs-downstream-only-as-reads-and-foreign-keys).

### MCP

Apps opt in via `MCPToolProvider` (`cmd/api/apps.go`) in `apps/<name>/mcp.go`; shared gating in `internal/platform/mcptools`. Write tools need a justification under [MCP write tools](../docs/product/agents.md#mcp-write-tools-are-opt-in-per-app-behind-a-write-grant).

## Linting

- Config: repo-root `.golangci.yml` (shared with `kobo-gateway/`). Limits: line length 88, `gci` order standard → default → `prefix(tools.xdoubleu.com)`, `funlen` 100 lines/50 statements, `cyclop` 30. `nolintlint` requires a reason except for `funlen`/`gocognit`/`lll`.
- `depguard`: `apps/<name>/internal/...` is app-private; services can't import Connect, repositories `net/http`.
- Run `make lint/fix` last; `GOLANGCI_LINT_CACHE` is per-checkout.

## Testing

- No DB mocking: integration tests hit real Postgres (17, as in production); other mocks: `internal/mocks/`.
- `make test/cov/diff` (`scripts/diff_coverage.sh`) prints a gate; CI runs it on PRs → [engineering/ci-and-deploy](../docs/engineering/ci-and-deploy.md#gate-on-coverage-of-changed-lines-not-whole-file-percentages).
- **One Postgres container (`api-db-1`) is shared by every worktree.** `docker-compose down` and `make db/reset` hit all sessions; never stop it. `relation ... does not exist` is leftover state, teardown, or (CI only) a `global.*` table a test assumed: `cmd/api` creates those, so fake the interface or create it (`feeds` does).
- **`relation "X" already exists` panic** = another worktree's DDL ran without its `goose_db_version` row (in `global`; check via `docker exec api-db-1 psql`). If the schema matches, insert the row.
- **Concurrent `go test` from two worktrees races on fixtures**, e.g. `TestAppsMCPCallAllToolsAsAdmin`. Re-run alone first.
- No Docker? Try `scripts/session-start.sh`, or in a sandbox `scripts/sandbox_postgres.sh` (also migrates a fresh cluster). Modules resolve offline; build before reporting a gap.
- Bug fixes: failing test first. Reproduce production state via the MCP read tools; commit external input's **real bytes** as gzipped `testdata/` from the app's own client (example: `apps/feeds/internal/services/scrape_live_internal_test.go`).
- A bug closes on production observation or user confirmation, not a green suite.
- `git stash` is repo-global: never blind-`pop`.
- Backfill migrations: test against a row built to predate the migration, not only fresh rows.
- Kobo firmware can't be verified server-side: say so in the PR; the user's retest is acceptance.

- `go: no such tool "covdata"`: sandbox artifact; rerun `scripts/session-start.sh`.

`ROLE=workers` runs only `StartWorkers()` jobs; `heapWatchThreshold` stays under deploy caps.

## File size

Go files projected over ~300 lines need a split: tests by feature/handler group, source by concern.
