# monitoring-sweep: this repo

- **Gather script:** `node .agents/ops/monitoring-sweep/gather.mjs` prints the digest. `context-use.mjs` (same folder) prints the session's context-token use. A routine's outcome ends with a `Routes:` line naming the proxy routes the job had.
- Alert rules: `infra/prometheus-rules/alerts.yml`; Alertmanager delivers them to the factory. The self-correcting rule proposes changes there.
- Errors: Sentry's hosted MCP; cross-check the `IssueSentryUnresolved` gauge. An issue titled `Factory job setup failed: <cause> (<repo>)` is a sandbox setup failure (empty `node_modules`, unreachable registry, missing tool); its count is jobs hit, and its workstream is the sandbox fix.
- Board search for an error: `factory_list_tasks(signal: "sentry:<id>")` (matches body or comment). Fix PRs carry `Fixes <SHORT-ID>`.
- Extra sources: `get_storage_stats` (`.latest.orphanCount`/`orphanKeys`), `get_slow_transactions` (informational p95), `prom_query` for raw gauges (`issue_signal_collector.go`). The gauge lags ~5 min; don't poll it.
- Lingering-PR "routine comment" author: `xdoubleu-routines`.
- Subagents read `AGENTS.md` plus `api/AGENTS.md` or `web/AGENTS.md`.
