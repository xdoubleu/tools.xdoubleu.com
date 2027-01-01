# Alerts: engineering

How Alerts is built, and the technical decisions behind it.

## Constraints

- Alerts is a headless Go service: ingest HTTP endpoints, matching, delivery, push, jobs and metrics, without its own web pages or React Router container. Ingest endpoints are direct Go HTTP routes behind agentgateway.
- Its public surface is ingest-only: Alertmanager, Sentry and PostHog post to `alerts.xdoubleu.com/ingest/...` behind agentgateway with a Pocket ID ingest key, and nothing else answers publicly. The delivery log/API, metrics and jobs stay internal.
- Routing rules are plain checked-in repository configuration, validated in CI and loaded read-only by the service. There is no rule API or rule table; changing a rule ships with the deploy.
- Todos hook targets are named in the same configuration; Todos keeps the hooks themselves. Ingest keys come from Pocket ID, made and withdrawn there.
- Runtime state stays in Alerts' own database for deliveries and issue signals; device push subscriptions live in the platform's shared push service. The delivery log is read through the API, metrics and logs.
- Board tasks carry a stable external id from the alert's source, rule and fingerprint, so a resolved alert can find and close the card it opened.
- Issue-signal collection exposes item identities so a board hook can create and close one card per failing PR, security alert, Sentry issue, slow job or similar, with the diagnostic fields an agent needs; closing or resolving the item closes its linked card.
- Prometheus alert rules and Alertmanager routes stay in infrastructure config; Alerts routing rules are app config, not Tofu. Monitoring scope stays environment config and vendor tokens still come from Connections.
- Urgent delivery does not depend on another app being up; the bridge is its own container.

## Direction

- Browser push subscriptions use the platform's shared push surface rather than an Alerts page.

## Tried and rejected

- A rule CRUD API and UI backed by Postgres: policy lived in runtime state, drifted from the repository and needed its own page. Checked-in config keeps review and rollback in Git.
- Tofu for alert routing rules: host infrastructure config for app policy; plain repository config matches the service's deploy.
- A React Router front end for rules, hooks, deliveries and ingest keys: a server-only service needs no browser surface.
- Editing rules live to mute noise: a deploy is the wrong latency; Alertmanager silences stay runtime.
