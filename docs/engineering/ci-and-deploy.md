# CI and deploy

How changes are checked, built and shipped.

## Gate on coverage of changed lines, not whole-file percentages

**Why.** Whole-file percentages mislead both ways: a one-line edit to a gappy file fails,
while an untested new function hides in a well-covered file.

Gate on **lines changed vs `origin/main`**, locally and in CI. The test workflows run the scripts on pull requests; there is no third-party coverage service (Codecov was dropped in T-300 after repeated outages blocked `ci-pass`):

- `npm run test:cov:diff` runs `diff-coverage lcov`; `make test/cov/diff` runs
  `diff-coverage go`; `make test/cov/per-pkg` runs `diff-coverage merge`. All go
  through `scripts/diff_coverage.sh`, which runs `go tool diff-coverage` and passes
  this repo's globs.
- `lcov` fails a changed file under 80% line/branch on its changed lines, **or
  with no coverage data at all** (e.g. a new unimported file). Only files in
  `vite.config.ts`'s `test.coverage.include` count.
- `go` reports a conservative block-boundary-only number beside the gate, and
  reads the module prefix from `go.mod` (api, kobo-gateway, factory-runner,
  selfupdate). `menubar_darwin.go` and `factory-runner/cmd/factory-runner/entry.go`
  are excluded.
- Mutation testing (`make test/mutation/diff`, `npm run test:mutation:diff`,
  #1632) reuses the same diff scoping via `tools/diff_packages_go.py` /
  `tools/diff_files_ts.py`, built on `tools/diff_lines.py`, since the module
  doesn't expose the changed-file list. `make lint/docs/test` runs them against
  a scratch repo and checks that a helper error fails the targets.

The gate's logic lives in its own module, `github.com/xdoubleu/diff-coverage`, so other repos
(`check-in` first) can drop Codecov too. Threshold, base ref and include/exclude
globs are flags. A `tool` directive in each Go module's `go.mod` pins it, so
`go tool diff-coverage` is the same version locally and in CI; `web/` uses api's pin.

**Rejected.**

- **Whole-file thresholds** — misleading, as above.
- **Codecov's `codecov/patch`** — duplicated this gate, and its outages and
  deactivation blocked every merge.
- **octocov** — reads only lcov `SF`/`DA` records, so no branch coverage, and
  computes patch coverage only inside a PR through the GitHub API (100%
  elsewhere): no local gate, and a GitHub outage passes silently.
- **diff-cover** — no Go profile support, skips changed files with no coverage
  data, and folds branches into lines. Replaying a sidebar PR without its tests,
  ours failed AppShell (50% lines, 75% branches) and Sidebar (100% lines, 58%
  branches); diff-cover failed at 29% overall but could not have caught a
  Sidebar-only branch gap.

## The runner's `local-ci` status substitutes for the hosted jobs it covers

**Why.** Hosted CI re-runs, on Linux and macOS, gates a factory job already ran in its own
VM before the pull request opened. The macOS jobs are the largest cost, and a
factory job's head is exactly the commit the runner pushed.

- The **runner**, not the agent, runs `make ci` in the job VM after each push and
  posts one `local-ci` commit status with its GitHub App token: `pending` first,
  then `success` or `failure`. It posts only for an `agent/` branch it pushed.
- The status is tied to the pushed head SHA, so a new push invalidates it.
- The hosted `local-ci` job treats a pull request as covered only when a
  `local-ci` status exists on its head from a login ending `-factory[bot]`. The
  jobs `make ci` covers (`proto-check`, `api`, `web`) are then skipped; `ci-pass`
  passes on the runner's `success` for that SHA, or on the full hosted run.
- Human, Renovate and Dependabot pull requests carry no such status and always run
  the full hosted CI.
- Hosted on every pull request: `repo-checks` (docs budgets, conflict markers,
  workflows, skills, script-modes, deploy-version, feature-gate evidence), the
  build jobs the runner does not run, and one cheap sanity path. `main` deploy and
  docs budgets stay hosted.
- Trust is the App identity plus the exact head SHA; result signing can come later.

**Rejected.**

- **Branch name alone gates the jobs.** An agent branch whose runner failed to
  post would hang with no hosted run; the status is the marker that a runner owns
  the head.
- **Re-run the hosted workflow after the status lands.** The first run already
  spent the minutes this replaces.
- **Sign the result now.** The App identity and the pinned SHA are enough;
  signing adds key handling with no attacker model yet.

## Split kobo-gateway's cache write into a `workflow_run` job, keep the artifact handoff

**Why.** kobo-gateway needs cgo + AppKit, so it can't be a Docker build stage; its
binary and `.dmg` are only served as static downloads from the `api` image. It
uses `actions/cache` rather than BuildKit's cache ([engineering/ci-and-deploy](ci-and-deploy.md#use-buildkits-typegha-scoped-cache-not-hand-computed-hashfiles-keys)). A job that both
wrote the cache and ran on untrusted input was flagged by CodeQL as
`actions/cache-poisoning/direct-cache` (#1322), and no `if:` gate satisfied it.

No workflow both writes the cache and runs on untrusted input:

- **`build-kobo-gateway.yml`** (reachable from PRs) only **restores**
  `build-kobo-gateway-${{ hashFiles('kobo-gateway/**') }}`, builds on a miss,
  and uploads the `kobo-gateway-dist` artifact.
- **`build-api.yml`** downloads that run's artifact rather than the cache,
  fixing a restore-before-save race (#1192). `main.yml` gates
  `build-kobo-gateway` on `build-api`'s conditions so the artifact always
  exists.
- **`save-kobo-gateway-cache.yml`** is the only writer: `workflow_run` after a
  completed push-triggered `Main Workflow`, which always runs the default
  branch's workflow file. A Linux `lookup-only` check means the macOS runner
  starts only on a miss.

**Rejected.**

- **`if:`-gated write** — CodeQL doesn't treat a runtime `if:` as a sanitizer.
- **Publish to a durable URL (Release/GHCR)** (#1347) — breaks PR-time
  validation of the PR's own build, gains no latency (a cache hit is ~20s), and
  reintroduces the same untrusted-write pattern.

## Use BuildKit's `type=gha` scoped cache, not hand-computed `hashFiles()` keys

**Why.** `api` and `web` each build a multi-stage image with `docker buildx` and push to
their own GHCR repo. A hand-computed `hashFiles()` key shared across jobs
(#948) silently never hit: the web build hashed `web/**` after `npm ci`,
folding in `node_modules`.

- Cache with BuildKit's `type=gha,scope=<component>`; never reproduce a
  `hashFiles()` key across jobs.
- `build-api`/`build-kobo-gateway` are gated only on the subtrees they build
  from (including `web`, `proto` and `.github/workflows/**`).
- Push `:latest` + `:<sha>` only on push to `main`; PRs build without pushing.

**Rejected.**

- **Separate `docker-check` assembly job** (#900) — `build-push-action` already
  validates the build, and there's no merged image anymore.
- **Shared `hashFiles()` keys** — fail silently, as above.

## `RELEASE` is a runtime container env; compile-time stamp only for kobo-gateway

**Why.** Every artifact reports its commit. `api`/`web` are containers with a deploy-time
environment; kobo-gateway runs on users' machines with none.

- `api` (which also serves the SPA through `/env.js`): `RELEASE` is a runtime container `ENV`, not compiled in.
- kobo-gateway: compile-time `-X main.Release=...`. Its build is cached, so the
  bundled binary can be older than the deploy. `build-kobo-gateway.yml` writes
  the SHA it used to `dist/kobo-gateway/RELEASE`; `build-api.yml` passes it as
  the `KOBO_GATEWAY_RELEASE` build-arg; `gatewayNeedsUpdate` compares installed
  gateways against what's actually bundled.

### Sentry auto-resolve

The api (`Release`) and the web bundle (`sentryVitePlugin`) both use
`RELEASE=<sha>`, so one Sentry release covers both projects. The web build
links commits (`setCommits`), and `deploy-kamal` records a `production` deploy
after Kamal. A merged commit or PR body with `Fixes <SHORT-ID>` then resolves
the issue once that release deploys. Owner step: the Sentry GitHub integration
must be installed on the org, or commits don't link.

**Rejected.**

- **One SHA for everything** — would flag gateways stale on any deploy, and
  current when a cache hit meant no rebuild.
- **Compile-time stamp for api/web** — forces rebuilds and defeats layer
  caching for no benefit.

## Check for new Ubuntu releases with a local systemd timer, not an api job

**Why.** `jobs.UbuntuReleaseJob` compared Canonical's feed against a hardcoded baseline
that had to be bumped by hand after every upgrade. Nobody did, so it fired a
wrong alert.

Removed in favor of a systemd timer on the VPS that runs `do-release-upgrade -c`
and emails via Resend — no constant to maintain, nothing SSHing in. See
`infra/README.md`'s "Getting notified of a new Ubuntu LTS release".

**Rejected.**

- **Keep the job and bump the constant** — it goes stale exactly when nobody is
  looking.
- **api SSHes into the host** — hands the app a host shell for a notification.

## A deploy secret is declared in three places that must agree

- Enforced by: `make lint/kamal-secrets` (`api/scripts/check_kamal_secrets.sh`), CI job `API Kamal Secrets Lint`
- Issues: #1390, #1404, #1405, #1468, #1504, #1507, #1509, #1517, #1520

**Rule**

Every Kamal deploy secret appears in **all three** of:

1. `config/deploy.api.yml` — `env.secret:`
2. `.kamal/secrets`
3. the `Deploy api via Kamal` step's `env:` in `.github/workflows/main.yml`

A new secret also needs a `production` Environment secret; `infra/README.md`
holds the full list.

**Why**

A mismatch fails only at `kamal deploy` on `main`, post-merge:
`Secret 'X' not found in .kamal/secrets`.

### Worked examples

`check_kamal_secrets.sh` cross-checks the lists. `api-lint`'s gate includes
`config_api` so a config-only PR still runs it.

### What violating it looked like

- A new deploy secret broke the `main` deploy (#1390, fixed #1404); the lint
  followed (#1405).
- A secret named differently from the variable its service reads is consistent
  in all three lists yet inert in the container (#1517).
- A service deploying a third-party image needs a `registry:` block (Kamal
  requires credentials even for public images), no tag in `image` alongside
  `--version`, and a `service` label for `validate_image`; check with `kamal
  config` (#1509).
