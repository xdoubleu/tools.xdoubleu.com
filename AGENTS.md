# AGENTS.md

The repository contract for any coding agent. Repo agent config (skills, gates, doc budgets, wardcase narrowing) lives in `.agents/`; wardcase supplies the harness.

## Monorepo Overview

- `api/` — Go 1.27, one binary serving every app over ConnectRPC on a shared mux, plus the web build (`internal/platform/spa`). Each app owns a PostgreSQL schema; protos live in `proto/`.
- `web/` — Vite 8 / React 19 SPA served by the api.
- `kobo-gateway/` — separate macOS-only Go module, a downloadable menu-bar helper.
- `factory-runner/` — separate Go module, the Mac helper that pairs with the factory board and heartbeats.
- `wardcase/` — separate Go module: the job VM factory-runner imports, and a CLI running any harness in it.
- `wardkeep/` — separate Go module: the factory core (board models, services, `Store` ports) the api imports; never imports the api → [adr-0078](docs/adr-0078-wardkeep-factory-core.md).

Apps: games, books, feeds, recipes, mealplans, shoppinglist, trains (iRail journeys, live delays), learningpaths (agent-authored curricula, per-user), movies (TMDB backlog, per-user plus family-shared), taste (per-user stats, LLM profile and picks over apps' `ListConsumption`/`Find*`/`Want*`; owns favourite iTunes shows), todos (per-user tasks, projects, labels, subtasks; Inbox/Today/Upcoming views), polls (date polls voted on by unguessable share link without an account → [adr-0071](docs/adr-0071-polls-public-vote-links.md)). All are registered in `api/cmd/api/apps.go`; **migrations run in registration order**, so schema dependencies dictate the order.

**Platform** (`api/internal/platform/`): factory: its migrations run first, fatally.

Shared Go code: `api/internal/`. Each app: `api/apps/<name>/internal/{models,repositories,services,jobs,helper,mocks}`, `migrations/`, optional `pkg/`.

Read a module's own `AGENTS.md` before working in it.

**Deploy:** `api` is the root Kamal service and strips `/api` in-process (`api/cmd/api/kamal_proxy_shim.go`). Alerting is Prometheus rules + Alertmanager → [adr-0034](docs/adr-0034-vite-spa-served-by-the-api.md), [adr-0022](docs/adr-0022-prometheus-grafana-metrics.md), [adr-0087](docs/adr-0087-drop-grafana.md).

**Handler deadlines:** a response written after the server's `WriteTimeout` is cut. Requests get `httptools.RequestBudget`; longer routes go in `isLongRequest` → [adr-0017](docs/adr-0017-long-request-handler-deadlines.md).

## Production Safety Rules

- Moving a task to Ready is the approval agents rely on; agents may do it. Every PR auto-merges on green CI → [convention-unattended-agent-trust](docs/convention-unattended-agent-trust.md).
- **Never push to `main`** — it deploys without re-testing. Merge only on green CI.
- Every outbound fetch of a **user-supplied URL** goes through `api/internal/kit/safedial` (refuses non-public IPs; SSRF guard), never a bare `http.Client`.
- Never skip, disable, or quarantine a test, or bypass hooks/signing, unless a human asks for that specific exception.
- Deploy secrets are listed in three agreeing places (`make lint/kamal-secrets`) → [convention-deploy-secrets](docs/convention-deploy-secrets.md). `infra/README.md` has the full list.
- A migration that changes an existing column's meaning needs a backfill or a comment saying why not.

## Code Conventions

- **Prefer `ast-grep` over `grep`/`rg` for code** (e.g. `ast-grep run --pattern 'func Name($$$) $$$' --lang go`); use grep/rg for non-code files.
- **Concise docs and comments:** say each thing once, don't overexplain, don't restate the code, describe current behavior only, no issue numbers or history inline. `make lint/docs` enforces budgets → [convention-concise-docs-and-comments](docs/convention-concise-docs-and-comments.md).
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
make ci | flake/build | lint/docs | lint/skills | lint/workflows | lint/infra | lint/skills/test | lint/deploy-version

# proto changes: run BOTH generators (sandbox: …/local; gen/ conflicts: regenerate)
cd api && make proto/generate    # check: make proto/check
cd web && npm run generate       # check: npm run generate:check
```

`make ci` runs the `ci-pass` set (`scripts/ci.sh`), picking checks by the `changes` path filter (`scripts/ci_changes.sh`, vs origin/main): a line per check, JSON summary at `$CI_REPORT`; checks needing docker, nix, tofu or macOS report `skipped (reason)`. `CI_ALL=1` ignores the diff, `CI_DRY=1` only plans.

`sed -i` drops script modes: `make lint/script-modes`.

Generated stubs are committed, not linted. Add a target for any uncovered check.

## Task Lifecycle

Fresh branch off up-to-date `main`, board task before the first edit, lint/coverage/build gates, PR, CI green → [convention-task-lifecycle](docs/convention-task-lifecycle.md). Agents use `start-task`/`finish-task` inside wardcase.

## MCP

`/apps/mcp` (`api/cmd/api/mcp_apps.go`) exposes each app's read RPCs as `<app>_<rpc>` tools (own data only) plus the board's `factory_*` tools (handlers in `wardkeep/boardmcp`) and observability tools over tools-apps' own data and Prometheus metrics (`prom_query`, `get_alerts`, `get_logs`, …); vendor wrappers (Sentry, GitHub) are retired in favour of wardcase → [adr-0063](docs/adr-0063-integrations-through-wardcase-sessions.md). Mutating tools are opt-in per app behind a write grant ([adr-0076](docs/adr-0076-mcp-write-tools.md)): learningpaths, movies, todos and the draft-only `recipes_create_recipe`. Auth is first-party OAuth 2.1 with dynamic client registration → [adr-0006](docs/adr-0006-embedded-oauth21-authorization-server.md). Headless routines use client_credentials as the `service` role (observability, no user data) → [adr-0025](docs/adr-0025-machine-client-credentials-service-role.md). Agents use `agent` accounts with per-app grants (the board is `factory`) → [adr-0047](docs/adr-0047-first-class-agent-users.md), [adr-0048](docs/adr-0048-consent-delegates-to-agent-accounts.md), [adr-0039](docs/adr-0039-agent-accounts.md), [adr-0040](docs/adr-0040-factory-mcp-tools.md).

**Gap first:** if no MCP tool surfaces a production issue, or one returns wrong data, fix the tool before the issue → [convention-mcp-gap-first](docs/convention-mcp-gap-first.md).

## CI

`.github/workflows/main.yml` calls one lint+test workflow per module (`api`, `web`, `kobo-gateway`, `factory-runner`) and the build workflows behind a `changes` path filter; kobo-gateway and factory-runner jobs run on macOS, all in `nix develop`. **`ci-pass` is the required check.** Renovate bumps of a `buildGoTool` version in `flake.nix` get their hashes recomputed and pushed by `flake-tool-hashes.yml` (`scripts/flake_tool_hashes.sh`). `main` pushes rebuild and deploy, skip lint except docs budgets. Test jobs gate coverage of changed lines at 80% on PRs (`scripts/diff_coverage.sh`) → [adr-0013](docs/adr-0013-diff-scoped-coverage.md).

## Docs

Update this file when structure, packages, targets or conventions change. `docs/` holds ADRs (decisions and reasons) and conventions only, no specs — the code is the spec for current behavior. Register new docs below.

- **ADRs** (`make adr/new name=<slug>`):
  - [0002](docs/adr-0002-kobo-gateway-ci-cache-split.md) kobo CI
  - [0003](docs/adr-0003-buildkit-gha-cache-over-hashfiles.md) image cache
  - [0004](docs/adr-0004-runtime-release-env-vs-compile-stamp.md) `RELEASE`
  - [0005](docs/adr-0005-first-party-auth-replacing-gotrue.md) auth
  - [0006](docs/adr-0006-embedded-oauth21-authorization-server.md) OAuth AS
  - [0007](docs/adr-0007-dashboard-app-owns-public-sharing.md) dashboard (superseded)
  - [0008](docs/adr-0008-family-as-single-sharing-concept.md) family sharing
  - [0010](docs/adr-0010-two-weekly-digest-emails.md) digests
  - [0012](docs/adr-0012-ubuntu-release-check-on-vps.md) Ubuntu check
  - [0013](docs/adr-0013-diff-scoped-coverage.md) diff coverage
  - [0015](docs/adr-0015-kobo-gateway-separate-module-and-toolchain-pin.md) kobo module
  - [0016](docs/adr-0016-kobo-gateway-loopback-tls-and-login-item.md) kobo TLS
  - [0017](docs/adr-0017-long-request-handler-deadlines.md) deadlines
  - [0021](docs/adr-0021-oauth-as-general-purpose-oidc-idp.md) OIDC IdP
  - [0022](docs/adr-0022-prometheus-grafana-metrics.md) Prometheus
  - [0024](docs/adr-0024-posthog-product-analytics.md) PostHog
  - [0025](docs/adr-0025-machine-client-credentials-service-role.md) routines identity
  - [0027](docs/adr-0027-offline-service-worker-and-persisted-swr.md) offline reads
  - [0028](docs/adr-0028-offline-write-outbox.md) writes
  - [0029](docs/adr-0029-cross-device-reading-positions.md) reading positions
  - [0030](docs/adr-0030-readium-web-reader.md) Readium
  - [0031](docs/adr-0031-physical-copy-page-sync.md) physical pages
  - [0032](docs/adr-0032-openrouter-llm-for-taste.md) OpenRouter
  - [0033](docs/adr-0033-shared-family-movies-list-and-taste.md) sharing
  - [0034](docs/adr-0034-vite-spa-served-by-the-api.md) SPA
  - [0035](docs/adr-0035-trains-on-irail.md) iRail
  - [0036](docs/adr-0036-kobo-gateway-native-appkit-menu-bar.md) kobo AppKit
  - [0037](docs/adr-0037-fosite-successor.md) fosite
  - [0038](docs/adr-0038-downstream-cross-schema-reads.md) cross-schema
  - [0039](docs/adr-0039-agent-accounts.md) agent accounts
  - [0040](docs/adr-0040-factory-mcp-tools.md) board tools
  - [0041](docs/adr-0041-factory-runner-pairing.md) runner pairing
  - [0042](docs/adr-0042-factory-runner-distribution.md) distribution
  - [0043](docs/adr-0043-factory-runner-sandbox.md) sandbox
  - [0044](docs/adr-0044-factory-jobs-queue.md) jobs queue
  - [0045](docs/adr-0045-factory-github-app.md) GitHub App
  - [0046](docs/adr-0046-platform-respike.md) respike
  - [0047](docs/adr-0047-first-class-agent-users.md) agents
  - [0048](docs/adr-0048-consent-delegates-to-agent-accounts.md) delegation
  - [0049](docs/adr-0049-factory-runner-menu-bar.md) menu bar
  - [0050](docs/adr-0050-global-navigation-model.md) shell
  - [0052](docs/adr-0052-factory-scheduled-routines.md) routines
  - [0053](docs/adr-0053-keep-first-party-auth.md) auth
  - [0054](docs/adr-0054-agent-job-sandbox-spike.md) sandbox
  - [0055](docs/adr-0055-wardcase-harness-sandbox.md) wardcase
  - [0056](docs/adr-0056-components-not-a-self-hostable-platform.md) components
  - [0057](docs/adr-0057-agents-act-for-their-principal.md) principal
  - [0059](docs/adr-0059-wardcase-mcp-servers-on-host.md) wardcase MCP
  - [0060](docs/adr-0060-wardcase-interactive-sessions-over-acp.md) ACP
  - [0061](docs/adr-0061-factory-chat-runner-bridge.md) chat
  - [0062](docs/adr-0062-chat-questions-as-cards.md) questions
  - [0063](docs/adr-0063-integrations-through-wardcase-sessions.md) integrations
  - [0064](docs/adr-0064-wardcase-code-mode.md) code mode
  - [0065](docs/adr-0065-alerts-through-the-factory.md) alerts
  - [0066](docs/adr-0066-github-app-coverage-deep-link.md) app coverage · [0067](docs/adr-0067-feeds-curated-ranked-feed.md) curated feed · [0068](docs/adr-0068-wardcase-providers-and-harnesses.md) providers
  - [0069](docs/adr-0069-lingering-pull-requests.md) lingering PRs · [0071](docs/adr-0071-polls-public-vote-links.md) vote links · [0072](docs/adr-0072-local-ci-runner-status.md) local CI · [0073](docs/adr-0073-agent-config-layout.md) agent config · [0074](docs/adr-0074-books-games-own-stats.md) stats in apps
  - [0075](docs/adr-0075-docs-live-with-their-code.md) docs · [0076](docs/adr-0076-mcp-write-tools.md) MCP writes · [0077](docs/adr-0077-wardcase-pentest-audit-routes.md) pentest routes · [0078](docs/adr-0078-wardkeep-factory-core.md) wardkeep
  - [0079](docs/adr-0079-one-board-spa-for-hosted-and-local.md) one board SPA (reverted)
  - [0080](docs/adr-0080-wardkeep-remote-control-relay.md) remote-control relay (reverted)
  - [0081](docs/adr-0081-openshell-job-sandbox.md) OpenShell sandbox
  - [0082](docs/adr-0082-co-locate-app-backend-and-frontend.md) co-located apps
  - [0083](docs/adr-0083-todos-todoist-gap-audit.md) todos gaps
  - [0084](docs/adr-0084-factory-arms-dependency-prs.md) Renovate merges, factory lists held PRs
  - [0085](docs/adr-0085-wait-is-an-overlay-not-a-column.md) wait overlay · [0086](docs/adr-0086-books-wikidata-second-series-source.md) Wikidata series · [0087](docs/adr-0087-drop-grafana.md) drop-grafana · [0088](docs/adr-0088-agent-tooling-consolidation.md) agent tooling consolidation · [0089](docs/adr-0089-repo-environment-contract.md) repo environment contract
- **Conventions:** [concise-docs-and-comments](docs/convention-concise-docs-and-comments.md) · [hexagonal-apps](docs/convention-hexagonal-apps.md) · [database-queries](docs/convention-database-queries.md) · [task-lifecycle](docs/convention-task-lifecycle.md) · [deploy-secrets](docs/convention-deploy-secrets.md) · [feature-review-policy](docs/convention-feature-review-policy.md) · [mcp-gap-first](docs/convention-mcp-gap-first.md) · [ui-standards](docs/convention-ui-standards.md) · [unattended-agent-trust](docs/convention-unattended-agent-trust.md)
- Host-layer decisions: [`infra/README.md`](infra/README.md).
