# wardkeep/ — the factory core

**Separate Go module** (`tools.xdoubleu.com/wardkeep`) the api imports through a `replace`; it never imports the api or its `kit` ([adr-0078](../docs/adr-0078-wardkeep-factory-core.md)). depguard `factory-core` allows only `wardkeep/` and wardcase.

```text
models/    tasks, columns (Waiting included), jobs, runners, repos, signals
services/  board rules (TaskService.Move and its Ready guard), jobs, chats, routines; ports.go declares the Store interfaces
boardmcp/  the factory_ MCP tools behind `Auth` and `Presenter` ports: the api serves them to agent accounts, the local app to a job's own account
ui/        embeds the board SPA built from web/ (`make ui`) → [adr-0079](../docs/adr-0079-one-board-spa-for-hosted-and-local.md)
storage/   ErrNotFound and ErrConflict, which a Store returns
local/     the Wardkeep app: loopback-only server, config, Keychain namespace, board RPCs over `sqlite/`, `JobAPI` (runner.JobAPI in-process, push tokens from `PushCredentials`: `GHLogin` runs `gh auth token` on the host at push time, and without a login the job ends in Needs you with its work kept locally; the VM never holds the token, a test pins it; with a GitHub App entered in Settings (`GitHubSettings`: id and PEM in the Keychain, set on `services.GitHub` while running) pushes use `AppOrLogin`'s per-job scoped tokens instead; a repo added here is approved, as the runner reports no allowlist)
githubapp/ the GitHub App client (installation tokens, pull request reads, merge) and `Port`, its adapter to `services.GitHub`; the api and the local app both use it
webhook/   `Receiver`, the signed GitHub webhook (pull request, workflow run, status) the api and the local app mount
runner/    what a runner runs a job with: `JobRunner` (claim loop, attempts through wardcase's session API, gates, publish, CI verdict, chat bridge; the host sets `Activity`, `Preflight`, `Remount`, `DiskFree`, `MCP`, `Credentials`, `Proxy`), validate, `Git` clone and host checks, session cleanup, the `JobAPI` transport interface, the pull-request status and `Checks:`-line rules, routine prompts, the types the host injects (sandbox, harness, `Activity`) and the chat wire types; factory-runner's HTTP client implements it; `jobapitest` is the contract every transport runs
relay/    the remote-control relay the api mounts: pairs with the local app's tunnel, queues the owner's browser requests and relays them, holds no board → [adr-0080](../docs/adr-0080-wardkeep-remote-control-relay.md)
cmd/wardkeep/ its binary (`make run`)
gen/       factory.proto's Go stubs for `local/` (`make proto/generate`); the api never imports them, or the proto registry would hold the file twice
sqlite/    pure-Go SQLite stores (everything in `services/ports.go`) with embedded migrations
storetest/ the store contract suite; sqlite and the api's Postgres repositories both run it
```

- The api's Postgres repositories implement `services/ports.go`; `api/internal/platform/factory` adds auth, GitHub, Slack, transport and wiring.
- `make test | test/cov/diff | lint | build`; the api's gates re-run when this module changes.

- The local app binds loopback only and is the one actor `local/` trusts as the board: a request with `Sec-Fetch-Site: same-origin` may mark Ready or edit repos, any other client may not. Config is one file under the user config dir; Keychain items live under `local.KeychainService`.
- The app is its own runner: with `mode` set in the config (`claude` or `opencode`, plus `model` and `image`) `local.Run` pairs a runner (its token in the Keychain), then runs `runner.JobRunner` over `JobAPI`; wardcase's VM and harness stay invisible. A Ready task of a repo with auto-pickup runs end to end, and `StopJob` cancels it (the runner sees it on its next check-in). The job's VM reaches only its egress proxy on the job network's gateway, never the board, which listens on loopback; `NewJobRunner` refuses the board on the proxy's port and a test pins this. The VM and harness need macOS's `container` CLI, so only the wiring is tested here.
- A job's board tools reach the local app over loopback at `/apps/mcp`: the runner (`JobRunner.BoardURL`) trades the job's client id and secret (`local.JobAccounts`, the `services.JobAccounts` port) at `/oauth/token` for a ten-minute token scoped to its task, which the egress proxy adds so the VM holds none. Ending the job revokes both; the service guard stops a job moving tasks, Ready included.
- Onboarding needs no engine CLI: the one config (`mcp` servers beside `mode`, `model`, `image`) and the Keychain namespace hold everything, and `/settings` (board-only, same-origin) sets provider keys and signs MCP servers in through wardcase's `session` API (`MCPServersFor`, `SignInMCPFor`); `wardcase` stays an advanced and debug command.
- **GitHub App (local):** without one, tracking is off (`PollPullRequests` and the deploy state do nothing) and `GET /local/github-app` and the board's Settings say why; `PUT` takes the id, PEM and optional webhook secret from the board's own page only. With one, `PollPullRequests` runs every five minutes and a merged pull request moves its task to Testing. `POST /github-webhook` sits outside the loopback Host check (GitHub's signature is its authentication) and answers 503 without a secret, so it works when a tunnel reaches the app. The deploy state stays unknown locally (`LocalRelease`).
- With `relay` (and a one-time `relayCode`) in the config, `local/tunnel.go` polls the relay and replays its requests against the board handler; only `tunnelAllowed` requests get through, and the board works the same with the relay down.
- **Routines (local):** `local.Scheduler` runs `JobService.EnqueueDueRoutines` every minute in the app, so an enabled routine with no job inside its interval queues one, runs missed during sleep coalesce into one, and disabling stops the next tick. The Settings page's Routines section uses `/local/routines`, whose changes the services allow the board's own page only ([adr-0052](../docs/adr-0052-factory-scheduled-routines.md)).
