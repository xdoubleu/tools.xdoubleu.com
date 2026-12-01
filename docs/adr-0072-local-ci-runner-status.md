# ADR-0072: The runner's `local-ci` status substitutes for the hosted jobs it covers

- Status: Accepted
- Issues: T-1055; related T-943, T-944, T-945
- Affects: `.github/workflows/main.yml`, `factory-runner/internal/runner/localci.go`

## Context

Hosted CI re-runs, on Linux and macOS, gates a factory job already ran in its own
VM before the pull request opened. The macOS jobs are the largest cost, and a
factory job's head is exactly the commit the runner pushed.

## Decision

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

## Alternatives considered

- **Branch name alone gates the jobs.** An agent branch whose runner failed to
  post would hang with no hosted run; the status is the marker that a runner owns
  the head.
- **Re-run the hosted workflow after the status lands.** The first run already
  spent the minutes this replaces.
- **Sign the result now.** The App identity and the pinned SHA are enough;
  signing adds key handling with no attacker model yet.

## Consequences

- A `pending` status left by a dead runner blocks the pull request until `ci-pass`
  times out (90 minutes); a runner that resumes the job reposts on the same head
  and resolves it. Detection is best-effort: a failure there falls back to the
  full hosted run rather than failing the pull request.
- The macOS jobs (`kobo-gateway`, `factory-runner`) are **not** covered yet:
  `make ci` skips them in the Linux job VM, so they still run hosted. Running them
  natively on the Mac is the next saving.
- The board's local-ci vs ci-pass comparison metric reads the same status through
  the App's Status webhook; the gating reads the status API directly and does not
  depend on that subscription.

## Revisit when

The runner runs the macOS gates natively, so `local-ci` can cover the macOS jobs
too.
