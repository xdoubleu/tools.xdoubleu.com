# wardkeep/ — the factory core

**Separate Go module** (`tools.xdoubleu.com/wardkeep`) the api imports through a `replace`; it never imports the api or its `kit` ([adr-0078](../docs/adr-0078-wardkeep-factory-core.md)). depguard `factory-core` allows only `wardkeep/` and wardcase.

```text
models/    tasks, columns (Waiting included), jobs, runners, repos, signals
services/  board rules (TaskService.Move and its Ready guard), jobs, chats, routines; ports.go declares the Store interfaces
ui/        embeds the board SPA built from web/ (`make ui`) → [adr-0079](../docs/adr-0079-one-board-spa-for-hosted-and-local.md)
storage/   ErrNotFound and ErrConflict, which a Store returns
local/     the Wardkeep app: loopback-only server, config, Keychain namespace, board RPCs over `sqlite/`, `JobAPI` (runner.JobAPI in-process; a repo added here is approved, as the runner reports no allowlist)
runner/    what a runner runs a job with: `JobRunner` (claim loop, attempts through wardcase's session API, gates, publish, CI verdict, chat bridge; the host sets `Activity`, `Preflight`, `Remount`, `DiskFree`, `MCP`, `Credentials`, `Proxy`), validate, `Git` clone and host checks, session cleanup, the `JobAPI` transport interface, the pull-request status and `Checks:`-line rules, routine prompts, the types the host injects (sandbox, harness, `Activity`) and the chat wire types; factory-runner's HTTP client implements it; `jobapitest` is the contract every transport runs
cmd/wardkeep/ its binary (`make run`)
gen/       factory.proto's Go stubs for `local/` (`make proto/generate`); the api never imports them, or the proto registry would hold the file twice
sqlite/    pure-Go SQLite stores (everything in `services/ports.go`) with embedded migrations
storetest/ the store contract suite; sqlite and the api's Postgres repositories both run it
```

- The api's Postgres repositories implement `services/ports.go`; `api/internal/platform/factory` adds auth, GitHub, Slack, transport and wiring.
- `make test | test/cov/diff | lint | build`; the api's gates re-run when this module changes.

- The local app binds loopback only and is the one actor `local/` trusts as the board: a request with `Sec-Fetch-Site: same-origin` may mark Ready or edit repos, any other client may not. Config is one file under the user config dir; Keychain items live under `local.KeychainService`.
