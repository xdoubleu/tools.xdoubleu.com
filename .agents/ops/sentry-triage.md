# sentry-triage: this repo

- Sentry is reached through its hosted MCP server (wardcase `[[mcp]] sentry`), not the tools-apps observability server ([engineering/observability](../../docs/engineering/observability.md#agents-reach-vendors-through-wardcase-on-borrowed-sign-in-sessions-alerts-have-one-entry-point)).
- Sentry resolves an issue on the deploy carrying `Fixes <SHORT-ID>` in the fix's PR body and commit; triage never resolves one.
- Find code with `ast-grep`.
