# apps/ — one app per schema

Each app owns a PostgreSQL schema and is registered in `cmd/api/apps.go` → [architecture](../../docs/platform/engineering/architecture.md). Import boundaries and cross-schema SQL are linted (`.golangci.yml`, `make lint/cross-schema`).

- No wide TEXT column in list queries or `RETURNING`; only single-row reads fetch it.
- Every `New*ServiceHandler` passes `app.ScrubInternalErrors`; work a request doesn't wait for uses `Base.Background.Go`.
- MCP write tools need a reason under [agents](../../docs/platform/product/agents.md).
