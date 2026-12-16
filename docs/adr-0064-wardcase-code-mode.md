# ADR-0064: wardcase code mode: agents can chain MCP calls in a script, and only its output enters context

- Status: Accepted
- Issues: T-947
- Affects: `wardcase/vm/harness.go`, `wardcase/internal/ward/mcp.go`, `wardcase/Containerfile`

## Context

Each MCP call's full result passes through the model's context. Bulk reads (board lists, PostHog, Sentry, `/monitoring` signals) cost the most context, and they also carry untrusted text such as event messages and PR bodies. Claude Code already defers tool schemas, so the cost now sits in results, not definitions. After [adr-0063](adr-0063-integrations-through-wardcase-sessions.md), CLIs like `gh` can be filtered in a shell; MCP-only sources can't.

## Decision

- At session start, wardcase calls `tools/list` on each configured server through its proxy route (`$WARDCASE_PROXY/mcp`, `/mcp-<name>`) and generates a TypeScript client under `/opt/wardcase/mcp/`. Inputs are typed from `inputSchema`; an output is typed where the tool declares `outputSchema` and is loose JSON otherwise.
- Agents run scripts with the image's Node (`node:26` runs TypeScript directly), so no new runtime and no dependencies. Calls go through the same proxy routes, so credentials never enter the VM and repo narrowing still applies.
- The client exposes **read and write tools**. A write happens inside a script run, which is the approval unit: the harness approves the script command interactively, and headless jobs get only `jobs = true` servers. The proxy logs each call (server, tool, size).
- Each server is set to `direct`, `script` or `both` in `[[mcp]]`; **`both` is the default**. A skill note steers: direct calls for single lookups, a script for multi-call or bulk work, and print fields rather than raw upstream text.
- **Measure first:** the first slice runs the monitoring-sweep gather step both ways. The generated client is built only if it saves a meaningful amount of context (about 30% or more) without losing findings.

## Measurement

Pending, no go/no-go yet. `.agents/skills/monitoring-sweep/gather.mjs` is the script side; the direct-vs-script run needs a session whose routes reach Sentry, GitHub and the board tools. A job session gets `403 not allowed` on `/mcp-sentry` and `/cred-gh` and `unknown tool` on `/mcp` (T-960).

## Alternatives considered

- A host-side `run_code` MCP tool: it adds a host component, although the proxy routes are already reachable from the VM.
- Deno or Bun: a new runtime in the image, with no gain over Node 26.
- Read-only client: it was the safer default, but the owner chose writes in scripts too.
- `script` as the default: single lookups get slower and the harness's per-tool view is lost.

## Consequences

- Several writes in one script run go through one approval; review is per script, not per call.
- Generated types are only as good as each server's schemas; our own tools-apps tools should declare `outputSchema`.
- A server whose tools change mid-session keeps the client generated at start.

## Revisit when

The measurement shows less than a meaningful saving, or harnesses ship their own code mode over MCP.
