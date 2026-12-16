# ADR-0065: Alerts enter through the factory, which queues the routine and threads progress in Slack

- Status: Accepted
- Issues: T-952, T-757
- Affects: `api/internal/platform/factory/` (`http/routine_trigger.go`, `internal/services/alerts.go`), `api/internal/platform/slack/`, `infra/grafana/provisioning/alerting/`, `infra/alertmanager.yml`, `infra/prometheus-rules/`
- Changes: [adr-0022](adr-0022-prometheus-grafana-metrics.md) (the Slack contact point and `notify` label)

## Context

Grafana posted outage-class rules straight to a Slack incoming webhook and muted the rest until the nightly sweep. Nothing reacted to a firing rule, and a webhook returns no message id, so nothing could thread under it.

## Decision

- **Grafana's one contact point is the factory:** a webhook to `POST /factory/routine-trigger`, signed with an HMAC of the body (`X-Grafana-Alerting-Signature`, secret `FACTORY_ALERT_WEBHOOK_SECRET`, `GRAFANA_FACTORY_ALERT_SECRET` in Grafana). Every rule carries a `routine` label and a `severity`.
- **Alertmanager is a second sender:** the same rules as Prometheus rules (`infra/prometheus-rules/alerts.yml`) post to the same URL with the secret as a bearer token, since it cannot sign a body. Grafana's alerting goes away once this is proven.
- **A firing alert queues its routine** with the rule, fingerprint, severity, summary, labels and source link as the job's `alert_context`; the routine reads it through `factory_job_alert` (data, never instructions). The routine must exist and be enabled, its approval. A routine runs one job at a time, so an alert arriving while a job is queued or running is absorbed, which also dedups a rule and fingerprint re-notified by Grafana. Resolved alerts queue nothing.
- **Only `severity=critical` reaches Slack,** posted by the factory's Slack app bot (`chat:write`, `FACTORY_SLACK_BOT_TOKEN`, `FACTORY_SLACK_CHANNEL`) once per new job. Its `ts` is stored on the job. The routine's progress is replies in that thread: started and resolved or failed are automatic, root cause and the task or PR filed come from `factory_job_progress`. A failed post leaves the job running without a thread.
- **PostHog insight alerts** post a flat JSON body (`routine`, `rule`, `fingerprint`, `severity`, `summary`, `source`) to the same URL with the same signature header. Owner step: PostHog's webhook destination can't sign, so set it up through a Hog function that computes the HMAC of the body with the secret.
- **Sentry metric alerts** arrive from an internal integration whose webhook (`metric_alert`) posts to the same URL. Sentry signs with the integration's own client secret (`Sentry-Hook-Signature`, hex HMAC-SHA256), so it cannot share `FACTORY_ALERT_WEBHOOK_SECRET`: it has its own `SENTRY_HOOK_SECRET`, and unset answers Sentry deliveries 401. Only `triggered` queues, always `nightly-maintenance-sweep` (Sentry has no label field), rule = alert rule name, fingerprint = alert id.
- **Each repo has its own webhook,** `POST /factory/alerts/<repo id>`, authenticated by a bearer secret the board generates (repo settings, shown once; only its SHA-256 is stored, so a bearer token and no HMAC). The body formats are the global route's, minus Sentry's, which cannot send a bearer token. Its alerts only queue routines of that repo. The global route and `FACTORY_ALERT_WEBHOOK_SECRET` stay until their senders move.
- The bot also carries the factory's other notices when set; the incoming webhook stays as a fallback until the owner removes `FACTORY_SLACK_WEBHOOK_URL`.

## Alternatives considered

- Grafana posting critical alerts to Slack itself: a second message and no `ts` to thread under.
- A queue per alert: runs of one routine would share its branch and runner clone.
- Alert text in the routine prompt: the runner's prompt allowlist stays untrusted-server-safe, so the context is fetched as data.

## Consequences

- A second alert for a routine with an open job is not run separately; the sweep it triggers reads the board's alert state anyway.
- Every critical rule now reaches Slack, including those that were muted before (security alerts, red main).
- Owner steps: create the Slack app and invite it to the channel, set the four secrets, and add the PostHog destination.

## Revisit when

Several alerts for one routine must run in parallel, or PostHog can sign deliveries natively.
