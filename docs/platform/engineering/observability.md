# Observability

How problems are detected, triaged and acted on.

## Intent

- Each tool has one job: Prometheus and Alertmanager own metrics and alerting, Sentry owns backend errors, PostHog owns product analytics and UX. Nothing else runs a dashboard.
- Detect, trigger and act are separate. Prometheus detects; every alert goes to the factory, which runs the rule's routine; the routine acts. Detection never writes upstream.
- Agents reach vendors through wardcase on borrowed sign-in sessions, never static tokens. tools-apps keeps only MCP tools with logic of its own (the board, its own signals, Prometheus, cross-source correlation).
- If no MCP tool surfaces a production issue, or one returns wrong data, fix the tool before investigating, so the blind spot doesn't recur.
- Sentry resolves its own issues when a deploy carries the fix.

## Constraints

- Verify that data arrived, not only that code shipped: a new metric is checked non-empty.
- Empty must look different from broken in every tool's answer.
- Record a job's phase timings when the phases exist, not when an incident forces it.

## Not

- A hand-rolled time-series store or Grafana dashboards: rarely opened, costly to keep.
- Self-hosted analytics: another service at personal scale.
- New tools-apps wrappers for vendor data: each action needs our own tool and costs context.
