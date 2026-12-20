# AGENTS.md

The repository contract for any coding agent. Repo agent config (gates, board and ops tool names, the plugins it needs) lives in `.agents/`; the skills come from the `xdoubleu/skills` marketplace and wardcase supplies the harness.

## Monorepo Overview

- `api/` — Go 1.27, one binary serving every app over ConnectRPC on a shared mux, plus the web build (`internal/platform/spa`). Each app owns a PostgreSQL schema; protos live in `proto/`.
- `web/` — Vite 8 / React 19 SPA served by the api.
- `kobo-gateway/` — separate macOS-only Go module, a downloadable menu-bar helper.
- `factory-runner/` — separate Go module, the Mac helper that pairs with the factory board and heartbeats.
- `wardcase/` — separate Go module: the job VM factory-runner imports, and a CLI running any harness in it.
- `wardkeep/` — separate Go module: the factory core (board models, services, `Store` ports) the api imports; never imports the api → [engineering/factory](docs/engineering/factory.md#wardkeep-is-the-factory-core-a-module-the-api-imports).

Apps: games, books, feeds, recipes, mealplans, shoppinglist, trains (iRail journeys, live delays), learningpaths (agent-authored curricula, per-user), movies (TMDB backlog, per-user plus family-shared), taste (per-user stats, LLM profile and picks over apps' `ListConsumption`/`Find*`/`Want*`; owns favourite iTunes shows), todos (per-user tasks, projects, labels, subtasks; Inbox/Today/Upcoming views), polls (date polls voted on by unguessable share link without an account → [product/sharing](docs/product/sharing.md#polls-are-voted-on-by-share-token-with-no-account)). All are registered in `api/cmd/api/apps.go`; **migrations run in registration order**, so schema dependencies dictate the order.

**Platform** (`api/internal/platform/`): factory: its migrations run first, fatally.

Shared Go code: `api/internal/`. Each app: `api/apps/<name>/internal/{models,repositories,services,jobs,helper,mocks}`, `migrations/`, optional `pkg/`.

Read a module's own `AGENTS.md` before working in it.

**Deploy:** `api` is the root Kamal service and strips `/api` in-process (`api/cmd/api/kamal_proxy_shim.go`). Alerting is Prometheus rules + Alertmanager → [engineering/architecture](docs/engineering/architecture.md#serve-a-vite--react-router-spa-from-the-api-with-no-node-service), [engineering/observability](docs/engineering/observability.md#prometheus-and-alertmanager-own-metrics-and-alerting), [engineering/observability](docs/engineering/observability.md#prometheus-and-alertmanager-own-metrics-and-alerting).

**Handler deadlines:** a response written after the server's `WriteTimeout` is cut. Requests get `httptools.RequestBudget`; longer routes go in `isLongRequest` → [engineering/architecture](docs/engineering/architecture.md#one-request-budget-under-the-servers-writetimeout).

## Production Safety Rules

- Moving a task to Ready is the approval agents rely on; agents may do it. Only Renovate auto-merges: the owner reviews and merges every other PR → [engineering/workflow](docs/engineering/workflow.md#a-ready-move-is-the-approval-for-unattended-work).
- **Never push to `main`** — it deploys without re-testing. Merge only on green CI.
- Every outbound fetch of a **user-supplied URL** goes through `api/internal/kit/safedial` (refuses non-public IPs; SSRF guard), never a bare `http.Client`.
- Never skip, disable, or quarantine a test, or bypass hooks/signing, unless a human asks for that specific exception.
- Deploy secrets are listed in three agreeing places (`make lint/kamal-secrets`) → [engineering/ci-and-deploy](docs/engineering/ci-and-deploy.md#a-deploy-secret-is-declared-in-three-places-that-must-agree). `infra/README.md` has the full list.
- A migration that changes an existing column's meaning needs a backfill or a comment saying why not.

## Code Conventions

- **Prefer `ast-grep` over `grep`/`rg` for code** (e.g. `ast-grep run --pattern 'func Name($$$) $$$' --lang go`); use grep/rg for non-code files.
- **Concise docs and comments:** say each thing once, don't overexplain, don't restate the code, describe current behavior only, no issue numbers, history or doc pointers in comments. `make lint/docs` enforces budgets → [engineering/workflow](docs/engineering/workflow.md#concise-docs-and-comments).
- **Don't read generated code** (`api/gen/`, `*/mocks/`, `web/lib/gen/`) — read the `.proto` or source interface.

## Commands

```bash
# api/ (needs `docker-compose up -d` for Postgres)
make run | test | build | lint | lint/fix | lint/vuln | test/cov/report
make test/mutation/diff     # gremlins on packages changed vs origin/main
make arch/diagram           # Mermaid package graph → api/package-graph.mmd

# web/
npm run dev | test | lint | lint:fix | build   # build is required before finishing web work
npm run test:mutation:diff  # StrykerJS on files changed vs origin/main
npx vitest run path/to/file.test.ts -t "test name"

# kobo-gateway/ (macOS only)
make build | dist | test | lint/fix

# factory-runner/, wardcase/, wardkeep/
make build | test | test/mutation/diff | lint/fix

# repo root
make ci | flake/build | lint/docs | lint/workflows | lint/infra | lint/deploy-version

# proto changes: run BOTH generators (sandbox: …/local; gen/ conflicts: regenerate)
cd api && make proto/generate    # check: make proto/check
cd web && npm run generate       # check: npm run generate:check
```

`make ci` runs the `ci-pass` set (`scripts/ci.sh`, inside `nix develop` when nix is present), picking checks by the `changes` path filter (`scripts/ci_changes.sh`, vs origin/main): a line per check, JSON summary at `$CI_REPORT`; checks needing docker, nix, tofu or macOS report `skipped (reason)`. `CI_ALL=1` ignores the diff, `CI_DRY=1` only plans.

`sed -i` drops script modes: `make lint/script-modes`.

**Dependencies:** manifests are `{api,wardkeep,wardcase,factory-runner,kobo-gateway,selfupdate}/go.mod` (`go get <module>@<fixed>` + `go mod tidy`, then the module's `make test lint`) and `web/package.json` (`npm install <pkg>@<fixed>`, then lint, test, build). Its `overrides` is one shared map: one override PR in flight.

Generated stubs are committed, not linted. Add a target for any uncovered check.

## Task Lifecycle

Fresh branch off up-to-date `main`, board task before the first edit, lint/coverage/build gates, PR, CI green → [engineering/workflow](docs/engineering/workflow.md#task-lifecycle). Agents use `start-task`/`finish-task` inside wardcase.

## MCP

`/apps/mcp` (`api/cmd/api/mcp_apps.go`) exposes each app's read RPCs as `<app>_<rpc>` tools (own data only) plus the board's `factory_*` tools (handlers in `wardkeep/boardmcp`) and observability tools over tools-apps' own data and Prometheus metrics (`prom_query`, `get_alerts`, `get_logs`, …); vendor wrappers (Sentry, GitHub) are retired in favour of wardcase → [engineering/observability](docs/engineering/observability.md#agents-reach-vendors-through-wardcase-on-borrowed-sign-in-sessions-alerts-have-one-entry-point). Mutating tools are opt-in per app behind a write grant ([product/agents](docs/product/agents.md#mcp-write-tools-are-opt-in-per-app-behind-a-write-grant)): learningpaths, movies, todos and the draft-only `recipes_create_recipe`. Auth is first-party OAuth 2.1 with dynamic client registration → [engineering/auth](docs/engineering/auth.md#embed-the-mcp-authorization-server-in-the-api-and-grant-offline_access-server-side). Headless routines use client_credentials as the `service` role (observability, no user data) → [engineering/auth](docs/engineering/auth.md#headless-routines-authenticate-by-client_credentials-as-an-observability-only-service-role). Agents use `agent` accounts with per-app grants (the board is `factory`) → [product/agents](docs/product/agents.md#agents-are-platform-users-with-granted-app-access), [product/agents](docs/product/agents.md#an-admin-delegates-an-mcp-client-to-an-agent-account-at-consent), [product/agents](docs/product/agents.md#agents-act-on-the-factory-board-under-their-own-accounts), [product/agents](docs/product/agents.md#the-boards-mcp-tools-are-for-agent-accounts-which-may-mark-a-task-ready).

**Gap first:** if no MCP tool surfaces a production issue, or one returns wrong data, fix the tool before the issue → [engineering/observability](docs/engineering/observability.md#fix-the-missing-mcp-tool-before-investigating-the-incident).

## CI

`.github/workflows/main.yml` calls one lint+test workflow per module (`api`, `web`, `kobo-gateway`, `factory-runner`) and the build workflows behind a `changes` path filter; kobo-gateway and factory-runner jobs run on macOS, all in `nix develop`. **`ci-pass` is the required check.** Renovate bumps of a `buildGoTool` version in `flake.nix` get their hashes recomputed and pushed by `flake-tool-hashes.yml` (`scripts/flake_tool_hashes.sh`). `main` pushes rebuild and deploy, skip lint except docs budgets. Test jobs gate coverage of changed lines at 80% on PRs (`scripts/diff_coverage.sh`) → [engineering/ci-and-deploy](docs/engineering/ci-and-deploy.md#gate-on-coverage-of-changed-lines-not-whole-file-percentages).

An infrastructure flake (a `proxy.golang.org` error, a setup failure and the missing-schema cascade after it) is re-run with `rerun-failed-jobs.yml`, not fixed. Factory job branches use the `agent` prefix (wardkeep `RedPRBranchPrefix`, mirrored in `.agents/repo.json`).

## Docs

Update this file when structure, packages, targets or conventions change. `docs/` records decisions and their reasons, by area, with no specs. The code is the spec for current behavior ([docs/README.md](docs/README.md)). Register a new area file below.

- **Product** (what it does): [agents](docs/product/agents.md) · [apps](docs/product/apps.md) · [factory](docs/product/factory.md) · [reading](docs/product/reading.md) · [sharing](docs/product/sharing.md) · [shell](docs/product/shell.md)
- **Engineering** (how it is built, and the rules to follow): [architecture](docs/engineering/architecture.md) · [auth](docs/engineering/auth.md) · [ci-and-deploy](docs/engineering/ci-and-deploy.md) · [factory](docs/engineering/factory.md) · [integrations](docs/engineering/integrations.md) · [kobo-gateway](docs/engineering/kobo-gateway.md) · [observability](docs/engineering/observability.md) · [wardcase](docs/engineering/wardcase.md) · [web](docs/engineering/web.md) · [workflow](docs/engineering/workflow.md)
- Host-layer decisions: [`infra/README.md`](infra/README.md).
