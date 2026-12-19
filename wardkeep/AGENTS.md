# wardkeep/ — the factory core

**Separate Go module** the api imports via `replace`; it never imports the api or its `kit` → [core](../docs/factory/engineering/core.md). depguard `factory-core` allows only `wardkeep/` and wardcase. `make help` lists targets.

## Map

- `models/`, `services/` — board rules; `services/ports.go` declares the `Store` interfaces the api's Postgres repositories implement.
- `storetest/` — the store contract suite every Store runs.
- `boardmcp/` — the `factory_*` MCP tools behind `Auth`/`Presenter` ports.
- `runner/` — the job loop a runner host runs (factory-runner sets its host fields); `jobapitest` is the transport contract.
- `githubapp/`, `webhook/` — GitHub App client and signed webhook.
- `ui/` embeds the board SPA built from `web/`; `gen/` stubs are never imported by the api.

## Red zones

- The api's gates re-run when this module changes; after a `go.mod` change tidy every module that replace-imports it (`factory/finish` checks `go mod tidy -diff`).
