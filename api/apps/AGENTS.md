# apps/ — one app per schema

Each app owns a PostgreSQL schema and is registered in `cmd/api/apps.go` → [architecture](../../docs/platform/engineering/architecture.md).

- Layout: `app.go`, `routes.go` (behind the `AppAccess` gate), `connect/` (plus optional `mcp/`, `http/`), `internal/{dtos,models,repositories,services,jobs,mocks}`, `migrations/`.
- `apps/<name>/internal` is private (depguard). Reach another app only through its exported methods or `apps/internal/consumption` (`ListConsumption`/`Find*`/`Want*`).
- Cross-schema SQL only `recipes ← mealplans ← shoppinglist` → [data](../../docs/platform/engineering/data.md).
- No wide TEXT column in list queries or `RETURNING`; only single-row reads fetch it.
- Every `New*ServiceHandler` passes `app.ScrubInternalErrors`; work a request doesn't wait for uses `Base.Background.Go`.
- `mealplans`, `shoppinglist`, `recipes` are family-scoped by `family_id`; shoppinglist stores stay per-user.
- MCP tools opt in via `MCPToolProvider`; write tools need a reason under [agents](../../docs/platform/product/agents.md).
- An app with its own rules has an `AGENTS.md` in its folder.
