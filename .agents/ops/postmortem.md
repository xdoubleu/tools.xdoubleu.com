# postmortem: this repo

- Evidence tools beyond config: `get_job_stats`, `get_database_stats`, `get_slow_transactions` (tools-apps MCP); `prom_query` covers host, Postgres and `/metrics` latency histograms. `get_logs` takes source, min_level, since/until, contains.
- The detection-gap list is the "gap first" section of [engineering/observability](../../docs/engineering/observability.md#fix-the-missing-mcp-tool-before-investigating-the-incident): add the gap there once its fix is known.
- Find code with `ast-grep`, then go-to-definition/find-references.
