# wardkeep/ — the factory core

**Separate Go module** (`tools.xdoubleu.com/wardkeep`) the api imports through a `replace`; it never imports the api or its `kit` ([engineering/factory](../docs/engineering/factory.md#wardkeep-is-the-factory-core-a-module-the-api-imports)). depguard `factory-core` allows only `wardkeep/` and wardcase.

```text
models/    tasks, columns, waits (an overlay on any column), jobs, runners, repos, signals
services/  board rules (TaskService.Move and its Ready guard), jobs, chats, routines; ports.go declares the Store interfaces
boardmcp/  the factory_ MCP tools behind `Auth` and `Presenter` ports: the api serves them to agent accounts
ui/        embeds the board SPA built from web/ (`make ui`); no longer embedded by a local app
storage/   ErrNotFound and ErrConflict, which a Store returns
githubapp/ the GitHub App client (installation tokens, pull request reads, merge) and `Port`, its adapter to `services.GitHub`; the api uses it
webhook/   `Receiver`, the signed GitHub webhook (pull request, workflow run, status) the api mounts
runner/    what a runner runs a job with: `JobRunner` (claim loop, attempts through wardcase's session API, gates, publish, CI verdict, chat bridge; the host sets `Activity`, `Preflight`, `SweepVMs`, `DiskFree`, `MCP`, `Credentials`, `Proxy`), validate, `Git` clone and host checks, session cleanup, the `JobAPI` transport interface, the pull-request status and `Checks:`-line rules, routine prompts, the types the host injects (sandbox, harness, `Activity`) and the chat wire types; factory-runner's HTTP client implements it; `jobapitest` is the contract every transport runs
gen/       factory.proto's Go stubs (`make proto/generate`); the api never imports them, or the proto registry would hold the file twice
storetest/ the store contract suite; the api's Postgres repositories run it
```

- **Removing a repo** archives it (`RepoService.Archive`, board page only): `RepoStore.List` drops it, `Get` still finds it, its tasks go read-only (`TaskService` writes, `JobService.Run` and enabling a routine answer a conflict), routines are disabled, queued jobs cancelled, and `NextReady` and `Claim` skip it.
- The api's Postgres repositories implement `services/ports.go`; `api/internal/platform/factory` adds auth, GitHub, Slack, transport and wiring.
- `make test | test/cov/diff | lint | build`; the api's gates re-run when this module changes.  `factory/finish` also runs `go mod tidy -diff` in every module that replace-imports it: tidy them after a `go.mod` change.

- **Monitoring (hosted):** `/factory/monitoring` (`MonitoringService.GetMonitoring`, admin only) reads `services.Monitor`'s sources: `FactoryHealth` (failed task jobs of the last week via `JobStore.FailedSince`, routines whose last run failed), the api's `sentrySource` (unresolved issues of each repo's `SentryProjects`, through `sentryapi.Client`) and `githubapp.Source` (`Findings` per repo, cached a minute). A source that errors shows its error and counts nothing. The GitHub App needs read on actions, checks, pull requests, code scanning (`security_events`), Dependabot alerts and secret scanning alerts; the first three keep working without the last three.
