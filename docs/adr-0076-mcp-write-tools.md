# ADR-0076: MCP write tools are opt-in per app behind a write grant

- Status: Accepted
- Issues: #1473, #1989, #2714, T-901
- Affects: `api/internal/platform/mcptools/`, `api/apps/*/mcp/`, `AGENTS.md`
- Folds: adr-0023 (learningpaths), adr-0026 (recipes), adr-0058 (movies),
  adr-0070 (todos)

## Context

Every per-app MCP tool starts read-only. An agent needs to write in some apps
(author learning paths, save recipes, change a movie backlog, manage tasks),
which read-only tools can't deliver. Each app that added a write tool recorded
its own ADR; the rule they share is one decision.

## Decision

An app's MCP write tools are opt-in and need a real agent-authoring
justification. When enabled:

- Each wraps the same service call the site uses, so validation and storage are
  identical.
- The caller's identity and family come from context, never an argument; there
  is no cross-user write.
- They are gated by `RequireAppWrite` (an app grant with `write`), beside the
  read tools' `RequireAppAccess`.
- A write tool never widens what the app can do: recipes' stay draft-preserving
  (no publish), todos' update is partial, movies' add is idempotent. Those
  behaviours are specs and live in the tool code.

The default stays read-only. A new app's write tools need their own
justification, not a new ADR each.

## Alternatives considered

- **Read-only tools, mutate via the UI** — defeats agent authoring.
- **One shared write gate for every app** — an app grant would silently become
  write access everywhere; `RequireAppWrite` bounds it per app.
- **A separate ADR per app** — the same decision restated; the shared rule is
  here and each app's specifics are in its code.

## Consequences

- A `write` grant on an app lets an agent change everything that app shows the
  caller.
- Tool names, arguments and per-app behaviour are in the code and its tests.

## Revisit when

An app needs a write the shared trust model can't express.
