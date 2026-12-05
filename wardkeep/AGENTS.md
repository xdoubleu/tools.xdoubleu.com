# wardkeep/ — the factory core

**Separate Go module** (`tools.xdoubleu.com/wardkeep`) the api imports through a `replace`; it never imports the api or its `kit` ([adr-0078](../docs/adr-0078-wardkeep-factory-core.md)). depguard `factory-core` allows only `wardkeep/` and wardcase.

```text
models/    tasks, columns (Waiting included), jobs, runners, repos, signals
services/  board rules (TaskService.Move and its Ready guard), jobs, chats, routines; ports.go declares the Store interfaces
ui/        embeds the board SPA built from web/ (`make ui`) → [adr-0079](../docs/adr-0079-one-board-spa-for-hosted-and-local.md)
storage/   ErrNotFound and ErrConflict, which a Store returns
sqlite/    pure-Go SQLite stores (tasks, repos, settings) with embedded migrations; the other stores follow
storetest/ the store contract suite; sqlite and the api's Postgres repositories both run it
```

- The api's Postgres repositories implement `services/ports.go`; `api/internal/platform/factory` adds auth, GitHub, Slack, transport and wiring.
- `make test | test/cov/diff | lint | build`; the api's gates re-run when this module changes.
