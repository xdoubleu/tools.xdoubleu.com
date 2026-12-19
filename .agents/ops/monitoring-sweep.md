# monitoring-sweep: this repo

- Alert rules: `infra/prometheus-rules/alerts.yml`; Alertmanager delivers them to the factory. The self-correcting rule proposes changes there.
- Errors: Sentry's hosted MCP; cross-check the `IssueSentryUnresolved` gauge.
- Fix PRs carry `Fixes <SHORT-ID>`.
- `ops.gather` adds `get_storage_stats` (orphans) and `get_slow_transactions` (informational p95); `prom_query` for raw gauges (`issue_signal_collector.go`). The gauge lags ~5 min; don't poll it.
- Subagents read `AGENTS.md` plus `api/AGENTS.md` or `web/AGENTS.md`.
