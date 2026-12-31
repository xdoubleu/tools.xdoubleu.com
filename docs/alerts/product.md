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

- Rules are explicit matches on source, rule and severity; a missing or disabled rule records the alert as ignored instead of guessing a destination.
- A Todos destination posts through a Todos webhook hook; the board route is the system Factory board.
- Alert limits and vendor tokens never live in this app: Connections holds the tokens, and the monitoring scope is configuration.
- Nothing urgent depends on an app being down; the bridge is its own service.

## Not

- A metrics or log store: Prometheus and the log store keep those.
- Posting every alert to a chat channel.
- Extra metric alert rules for Sentry and PostHog sources: those stay off for now.

## Direction

- More projects and Sentry projects in a runtime registry are deferred; the current environment-configured scope stays.
