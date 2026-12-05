# docs/

The "why" behind the codebase. The code is the spec for current behavior; nothing here describes how a subsystem works today.

- **ADR** — a decision, the alternatives considered, and its consequences. It must record a choice that is hard to reverse, with real alternatives a future agent might otherwise undo ([adr-0073](adr-0073-docs-live-with-their-code.md)). A business rule, feature wiring or superseded history is not an ADR: it lives in the code, a test or git.
- **Convention** — a rule contributors and agents follow.
- **Spec** — a record of something outside the repo's code (e.g. a claude.ai routine's prompt text).

Create an ADR with `make adr/new name=<slug> [label=<index label>]` (next free number vs `origin/main`, index line added; the index is one ADR per line so concurrent branches don't conflict). Start a convention from `TEMPLATE-convention.md`. Keep it short ([convention-concise-docs-and-comments](convention-concise-docs-and-comments.md)). The index is the "Docs" section of the root [`AGENTS.md`](../AGENTS.md); register new documents there. Each document lists its own issues.

An ADR lives in the repo whose code it governs and moves with it, keeping its number. Shared conventions travel as marketplace plugins, not a docs repo ([adr-0073](adr-0073-docs-live-with-their-code.md)).

## Removed and folded ADRs

No stub files: this is the one redirect list.

| ADR | Disposition | Where it went |
| --- | --- | --- |
| 0001 | removed | superseded by [0034](adr-0034-vite-spa-served-by-the-api.md) and [0046](adr-0046-platform-respike.md) |
| 0009 | removed | superseded; `sentrytools` folded back into `api/internal/kit` |
| 0011 | removed | superseded; the classification was deleted |
| 0014 | removed | superseded by [0055](adr-0055-wardcase-harness-sandbox.md) |
| 0018 | shrunk | rule and tests at `api/apps/games/internal/services/steam.go` |
| 0019 | removed | superseded by [0035](adr-0035-trains-on-irail.md) |
| 0020 | removed | superseded by [0022](adr-0022-prometheus-grafana-metrics.md) |
| 0023 | folded | [0074](adr-0074-mcp-write-tools.md) |
| 0026 | folded | [0074](adr-0074-mcp-write-tools.md) |
| 0051 | removed | superseded by [0053](adr-0053-keep-first-party-auth.md) |
| 0058 | folded | [0074](adr-0074-mcp-write-tools.md) |
| 0067 | removed | not a decision; tracked by task T-925 |
| 0070 | folded | [0074](adr-0074-mcp-write-tools.md) |
