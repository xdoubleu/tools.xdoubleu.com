# Alerts: engineering

How Alerts is built, and the technical decisions behind it. Functional behavior and rules are in [product](product.md).

## Constraints

- Alerts is a Go service with ingest HTTP routes, matching, delivery, push, jobs and metrics, with no React Router container. Ingest routes are direct Go HTTP routes behind agentgateway.
- Only the ingest surface answers publicly (`alerts.xdoubleu.com/ingest/...`); the delivery API, metrics and jobs stay internal.
- Routing rules are checked-in repository config, validated in CI, loaded read-only and deployed with the service; there is no rule API or table. Rule semantics and destinations are in [product](product.md#constraints).
- Todos hook targets and Pocket ID ingest keys are named in that config; Todos keeps the hooks and Pocket ID owns the keys.
- Runtime state stays in Alerts' own database for deliveries and issue signals; device push subscriptions live in the platform's shared push service. The delivery log is read through the API, metrics and logs.
- Board cards carry a stable external id from the alert's source, rule and fingerprint, so a resolved alert can find and close the card it opened.
- Issue-signal collection exposes the item identity and diagnostic fields its board hook needs (see [product](product.md#constraints)); resolving or closing the item closes its card.
- Prometheus alert rules and Alertmanager routes stay in infrastructure config; Alerts routing rules are app config, not Tofu. Monitoring scope stays environment config and vendor tokens still come from Connections.
- The bridge is its own container, independent of other apps.

## Direction

- Browser push subscriptions use the platform's shared push surface rather than an Alerts page.

## Tried and rejected

- A rule CRUD API and UI backed by Postgres: policy lived in runtime state, drifted from the repository and needed its own page. Checked-in config keeps review and rollback in Git.
- Tofu for alert routing rules: host infrastructure config for app policy; plain repository config matches the service's deploy.
- Editing rules live to mute noise: a deploy is the wrong latency; Alertmanager silences stay runtime.
