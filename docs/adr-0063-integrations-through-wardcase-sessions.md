# ADR-0063: Agents reach vendors through wardcase on borrowed sign-in sessions; Grafana is the single alert entry point

- Status: Accepted
- Issues: T-757, T-756, T-950, T-951, T-952, T-953
- Affects: `wardcase/vm/egress_proxy.go`, `api/internal/platform/obs/`, `infra/grafana/provisioning/alerting/`, `.github/workflows/main.yml`, `web/vite.config.ts`

## Context

Agents reach Sentry and GitHub through tools-apps MCP wrappers over server-held OAuth connections, Grafana through its admin password, and PostHog through its own MCP signed in on the Mac ([adr-0059](adr-0059-wardcase-mcp-servers-on-host.md)). Grafana alerts only reach Slack, so routines poll. The agent is hostile ([adr-0043](adr-0043-factory-runner-sandbox.md)), wardcase must stand alone without this platform ([adr-0056](adr-0056-components-not-a-self-hostable-platform.md)), and the owner wants no static API tokens on the Mac.

## Decision

- **Detect, trigger and act are separate.** Grafana aggregates and detects. A firing rule triggers a factory routine through a webhook contact point, with the rule as job context; PostHog alerts use the same endpoint. The routine acts. Grafana never writes upstream, and wardcase never learns where a trigger came from.
- **Slack only for critical rules.** The routine handling one posts its progress as replies in that alert's thread.
- **Credentials are sign-in sessions held by wardcase on the host,** injected by its egress proxy per route; the VM sees a placeholder. In order of preference:
  1. borrow a vendor CLI's own OAuth session (`gh auth token`); no app to register;
  2. the vendor's MCP server with dynamic client registration (`wardcase mcp login`), e.g. Sentry's and PostHog's hosted servers;
  3. never a static API token.
- **Routes carry method and path rules,** reads by default, with writes listed explicitly.
- **wardcase defines a credential-provider seam,** so a factory could later supply server-minted tokens for runners off the Mac. It isn't built yet.
- **Sentry resolves its own issues:** the build associates commits with the release, CI marks the deploy after Kamal, and a fix carries `Fixes <SHORT-ID>`.
- **tools-apps keeps only tools with its own logic** (board, `/monitoring` signals, cross-source correlation). Vendor wrappers are retired once wardcase covers them, Sentry first.

## Alternatives considered

- Token in the VM: a hostile agent can use or leak it within its scope.
- Server-minted tokens per job: no token on the Mac, but wardcase would depend on this platform; kept as the provider seam.
- Only MCP wrappers in tools-apps: every action needs our own tool and costs context.
- Grafana acting itself: it has no upstream writes.

## Consequences

- **GitHub wrapper audit (T-953):** the `gh` credential route covers every
  GitHub wrapper, so `get_failing_pull_requests`, `get_workflow_runs`,
  `get_workflow_run_logs`, `get_security_alerts` and `dismiss_security_alert`
  left `/apps/mcp`. Kept: `get_project_issues_by_status` (a personal board's
  custom fields, which the GitHub MCP cannot resolve), `get_slow_transactions`
  (live Sentry plus our stored trends), `get_grafana_alerts` (Grafana has no
  sign-in route) and `prom_query`.
- A `gh` session carries the owner's full scopes; the route rules are the only narrowing.
- An expired or revoked session fails that route until the owner signs in again; the job's outcome names it.
- Grafana has no vendor sign-in. Its API wants a service-account token, so it stays an exception until a sign-in route is found.
- Sentry auto-resolve needs the Sentry GitHub integration for commit association.

## Revisit when

A runner runs off the owner's Mac, or a vendor offers neither a CLI OAuth session nor an MCP server with dynamic registration.
