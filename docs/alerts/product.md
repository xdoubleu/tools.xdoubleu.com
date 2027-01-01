# Alerts: product

One place where the platform's monitoring and app signals become work.

## Intent

- Incoming alerts from Alertmanager, Sentry and PostHog are matched by rules to one or more destinations: a Todos board hook and/or the owner's devices.
- Urgent alerts also reach the owner through web push, independently of the app they describe; there is no chat channel.
- Everything else lands on the Todos board as a task for the agents to pick up later.
- Issue signals (failing pull requests, red main, security alerts and unresolved Sentry issues) are collected on a timer and exposed as monitoring gauges so Prometheus can alert on them.
- Every incoming alert appears in a delivery log with its matched rule, destination, outcome and errors.
- Senders post to ingest endpoints and prove it with a Pocket ID ingest key. GitHub and Sentry credentials still come from Connections.

## Constraints

- Rules are explicit matches on source, rule and severity; a missing or disabled rule records the alert as ignored instead of guessing a destination. Rules are checked-in repository configuration, loaded read-only; an immediate mute is an Alertmanager silence, not a rule edit.
- A Todos destination posts through a Todos webhook hook named in the same configuration; the board route is the system Factory board. Todos keeps the hooks themselves.
- Ingest keys are made and withdrawn in Pocket ID directly; Alerts offers no key pages and keeps no key.
- Alerts is a headless Go service with no pages of its own: status, delivery log and signals are read through its API, metrics and logs.
- Alert limits and vendor tokens never live in this app: Connections holds the tokens, and the monitoring scope is configuration.
- Nothing urgent depends on an app being down; the bridge is its own service.
- A board card exists while its alert fires: resolving or clearing the alert closes the card, and a refire reopens or updates the same card.
- Issue-signal alerts are tracked per offending item, not as one aggregate card: each failing PR, security alert, Sentry issue, slow job or similar gets its own card, which closes when that PR merges or closes, the alert or Sentry issue is resolved, or the job clears.
- A board card carries enough diagnostic context for an agent monitoring the board to act on it: what failed, identifying ids or links, and where to read more.

## Not

- A web interface for rules, hooks, deliveries, settings or ingest keys.
- A metrics or log store: Prometheus and the log store keep those.
- Posting every alert to a chat channel.
- Extra metric alert rules for Sentry and PostHog sources: those stay off for now.

## Direction

- More projects and Sentry projects in a runtime registry are deferred; the current environment-configured scope stays.
