# ADR-0087: Drop Grafana; alerting is Prometheus rules and Alertmanager

- Status: Accepted
- Issues: T-1188, T-1189, T-1190, T-1191
- Affects: `infra/prometheus-rules/`, `infra/alertmanager.yml`, `infra/prometheus-compose.yml`, `api/internal/platform/factory/`
- Changes: [adr-0022](adr-0022-prometheus-grafana-metrics.md) (its Grafana topology, provisioning, SSO, Grafana-managed alerting and plugins are superseded); the second Kamal service of the retired ADR-0001 is gone; [adr-0065](adr-0065-alerts-through-the-factory.md) (the contact point is Alertmanager)

## Context

Sentry owns backend issues, PostHog product and UX, Prometheus host health and alerting. Grafana's dashboards were rarely opened, and its alert rules had no remaining job once the rules moved to Prometheus.

## Decision

- Alert rules live in `infra/prometheus-rules/alerts.yml` and are delivered by Alertmanager, whose one receiver is the factory's `/factory/routine-trigger`.
- The Grafana service, image, build workflow, dashboards, provisioning, `/grafana` proxy path, secrets (admin password, OAuth client secret, alert secret, datasource tokens) and the seeded `grafana` OAuth client are removed.
- Metrics stay explorable through the `prom_query` MCP tool.

## Alternatives considered

- Keep Grafana for dashboards only: still a service, image, SSO client and secrets to maintain for rarely used views.

## Consequences

- No dashboards; ad-hoc questions go through `prom_query` or Prometheus' API.
- Owner step: stop and remove the running Grafana container and Kamal service on the host.

## Revisit when

Dashboards are needed again for something the MCP tools and PostHog cannot answer.
