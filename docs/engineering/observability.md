# Observability

Metrics, alerting, analytics and how agents reach them.

## Prometheus and Alertmanager own metrics and alerting

**Why.** `internal/platform/observability/` once hand-rolled a TSDB and rule evaluator (~3,200 lines). Sentry owns backend issues and PostHog product and UX, so what was left needed only metrics and alerting. Grafana's dashboards were rarely opened, so it was dropped.

- **Prometheus over VictoriaMetrics**: VM saves ~200 MB RAM, not decisive with ~3 GB free. PromQL and its ecosystem win.
- **Topology**: Prometheus, Alertmanager and postgres_exporter are Tofu-managed compose accessories with no published ports, reachable only on the `kamal` network.
- **Alerting**: rules live in `infra/prometheus-rules/alerts.yml`: host CPU/memory/disk, p95 (`RequestP95High`/`JobP95High`), the `service-health` group and `TargetDown`/`TargetMissing`. Alertmanager's one receiver is the factory's `/factory/routine-trigger`, which queues the rule's routine and posts to Slack only for `severity=critical` ([product/factory](../product/factory.md#alerts-enter-through-the-factory-which-queues-the-routine-and-threads-progress-in-slack)).
- **Instrumentation**: `api` exposes unprefixed `/metrics` (`promhttp`) with `http_request_duration_seconds` and `job_duration_seconds` histograms. `IssueSignalCollectorJob` exports issue signals as gauges every 5 minutes (GitHub failing PRs, CI and security alerts, Sentry unresolved, R2 storage, schema sizes). The factory's `factory-collect-signals` job exports the `factory_*` gauges behind the `Factory*` rules.
- **MCP**: `prom_query` proxies Prometheus's `/api/v1/query` as raw JSON. `get_alerts` reads rule state from `/api/v1/rules?type=alert`.

### Hard-won invariants

Each of these was violated once. Keep them.

- **Discover `api` by Docker label, not DNS.** Kamal names containers `<service>-<role>-<version>` with no service-name alias, so `api` went unscraped for a whole retention window. Jobs use `docker_sd_configs` filtered on the `service` label. Prometheus needs the Docker socket (`:ro`) and the host's docker gid (`group_add`).
- **`up == 0` can't see a job that discovers nothing.** `TargetMissing` uses `absent(up{job=...})`.
- **Verify that data arrived, not just that code shipped.** After a metrics change, confirm with `prom_query` that each series is non-empty.
- **Reload Prometheus on config change.** `docker compose up -d` doesn't restart on a bind-mounted file's change, so `null_resource.prometheus` sends `kill -s HUP` after `up -d`.
- **Avoid the `job` label collision.** A metric's own `job` label becomes `exported_job`. `metric_relabel_configs` renames `job_duration_seconds`' label to `job_name`, and new gauges use other label names.
- **Aggregate away `instance`.** Each deploy mints a new `instance`, so per-instance expressions are wrapped in `min`/`max by (job)`.
- **The api's `GET /metrics` requires `Bearer OBSERVABILITY_INGEST_SECRET`**, delivered via `credentials_file`. If it is unset, the gate is skipped, not closed. `deploy-kamal` `needs` `infra-apply` so the token is sent before it's required.

**Rejected.**

- **VictoriaMetrics**: see above.
- **Keep Grafana for dashboards**: still a service, image, SSO client and secrets to maintain for rarely used views.
- **SMTP contact point**: replaced by the factory, which threads into Slack.

## PostHog Cloud (EU) for product analytics + session replay, no consent gate

**Why.** The original Web Vitals beacon ([engineering/observability](observability.md#prometheus-and-alertmanager-own-metrics-and-alerting)) was aggregate-only; it can't show where users get
stuck. Epic #1637 wants a scheduled routine to mine per-user events and replays
for friction. Every family member is an individual account ([product/sharing](../product/sharing.md#one-family-concept-replaces-per-app-sharing-and-standalone-contacts)).

- **PostHog Cloud, EU region**, not self-hosted.
- **Product analytics and full session replay on by default** for every family
  member, with no consent gate — a deliberate choice. A one-line passive
  notice sits in `/settings`, with no opt-out.
- **PostHog's default masking only**, including for `health/`.
- **Client-side only**: `web/src/instrument.ts` initializes it (like
  Sentry); the api only serves its key via `/env.js`. It no-ops when
  `POSTHOG_KEY` is unset.
- **Identify by `user_id`**: `GetCurrentUserResponse` gained `user_id`;
  `SWRProvider.tsx` calls `posthog.identify(currentUser.userId)` when it differs
  from the current `distinct_id`.
- **Web vitals** are posthog-js's native capture (`capture_performance.web_vitals`):
  `$web_vitals` events carry LCP/INP/CLS/FCP per `$pathname` and `$device_type`, so
  the UX routine ranks routes by `$web_vitals_CLS_value`. The custom beacon,
  `web_vital_cls` and the `web_vitals_seconds` alert were dropped (2026-12); a
  page-speed alert, if wanted, is a PostHog insight alert to the factory ([product/factory](../product/factory.md#alerts-enter-through-the-factory-which-queues-the-routine-and-threads-progress-in-slack)).
- **Custom events** go through `web/lib/analytics.ts` `track()`.
- **Dead clicks** are captured client-side (`capture_dead_clicks` in `web/src/instrument.ts`), so the project setting is not the gate.
- **Slow loading:** `web/lib/uxTiming.ts` sends `image_slow`, `image_failed` and `screen_slow` past `IMAGE_SLOW_MS`/`SCREEN_SLOW_MS`, never for cached images; `web/lib/uxTiming.sql` reads them (`ops.analyticsQueries`). The UX routine flags a p75 over 3000 ms (images) or 5000 ms (screens).
- **What the UX routine mines:** key flows such as books → update progress and recipes → add to meal plan → export shopping list; completion pairs such as `book_progress_dialog_opened` → `book_progress_updated`, by `source`. Task scopes: `reading`, `games`, `recipes`, `mealplans`, `shoppinglist`, else `platform`. Prevention lands in `web/eslint-rules/` or `web/scripts/mobile-audit.mjs`.
- **Runtime env via `window.__ENV__`** (like `getSentryDsn()`), not build-time env vars. `POSTHOG_KEY` is listed under `env.secret:` (like
  `SENTRY_DSN_WEB`); `POSTHOG_HOST` is `env.clear:`
  (`https://eu.i.posthog.com`).

**Rejected.**

- **Self-hosted** — another service to run for a personal-scale app.
- **Build-time env vars**: inconsistent with the runtime-env pattern.
- **Consent gate / opt-out / privacy policy** — explicitly out of scope (#1637).
- **Anonymous only** — loses per-person, cross-device correlation.

## Agents reach vendors through wardcase on borrowed sign-in sessions; alerts have one entry point

**Why.** Agents once reached Sentry and GitHub through tools-apps MCP wrappers over server-held OAuth connections, and PostHog through its own MCP signed in on the Mac ([engineering/wardcase](wardcase.md#wardcase-mcp-servers-are-device-config-signed-in-on-the-host)). Alerts only reached Slack, so routines polled. The agent is hostile ([engineering/factory](factory.md#each-job-runs-in-its-own-sandbox-and-the-agent-is-assumed-hostile)), wardcase must stand alone without this platform ([engineering/architecture](architecture.md#reusable-components-not-a-self-hostable-platform)), and the owner wants no static API tokens on the Mac.

- **Detect, trigger and act are separate.** Prometheus aggregates and detects. A firing rule triggers a factory routine through Alertmanager's webhook, with the rule as job context; PostHog alerts use the same endpoint. The routine acts. Detection never writes upstream, and wardcase never learns where a trigger came from.
- **Slack only for critical rules.** The routine handling one posts its progress as replies in that alert's thread.
- **Credentials are sign-in sessions held by wardcase on the host,** injected by its egress proxy per route; the VM sees a placeholder. In order of preference:
  1. borrow a vendor CLI's own OAuth session (`gh auth token`); no app to register;
  2. the vendor's MCP server with dynamic client registration (`wardcase mcp login`), e.g. Sentry's and PostHog's hosted servers;
  3. never a static API token.
- **Routes carry method and path rules,** reads by default, with writes listed explicitly.
- **wardcase defines a credential-provider seam,** so a factory could later supply server-minted tokens for runners off the Mac. It isn't built yet.
- **Sentry resolves its own issues:** the build associates commits with the release, CI marks the deploy after Kamal, and a fix carries `Fixes <SHORT-ID>`.
- **tools-apps keeps only tools with its own logic** (board, `/monitoring` signals, cross-source correlation). Vendor wrappers are retired once wardcase covers them, Sentry first.

**Rejected.**

- Token in the VM: a hostile agent can use or leak it within its scope.
- Server-minted tokens per job: no token on the Mac, but wardcase would depend on this platform; kept as the provider seam.
- Only MCP wrappers in tools-apps: every action needs our own tool and costs context.

## Fix the missing MCP tool before investigating the incident

- Enforced by: nothing but review
- Issues: #1027, #1195, #1214, #1357, #1374, #1377, #1397, #1424, #1453, #1459, #1554, #1564, #1616, #1818, #2034, #2226, #2365, #2656, #2674

**Rule**

If a production issue has **no MCP tool that surfaces it**, or a tool returns
wrong or incomplete data, **fix the tool first**, then investigate. Add a line
to the log below. For a vendor's data the fix is the vendor's route through
wardcase, or our own signals and Prometheus metrics — never a new tools-apps
wrapper ([engineering/observability](observability.md#agents-reach-vendors-through-wardcase-on-borrowed-sign-in-sessions-alerts-have-one-entry-point)).

**Why**

Otherwise the blind spot recurs. Each case below cost investigation time a
working tool would have saved, often requiring direct database access.

### Case log

- **#1027** — egress quota blown, no per-endpoint bytes. `usage_daily.bytes`;
  `get_usage_stats` reports it.
- **#1195** — OAuth reconnect loop unexplained. `get_oauth_connections` reports
  requested, granted, and required scopes.
- **#1214** — "why no email?" unanswerable. Per-source flags in
  `global.notification_settings`, via `get_notification_settings`.
- **#1357** — personal project board unreadable by GitHub MCP.
  `get_project_issues_by_status` uses GraphQL with the admin token; added
  `read:project` (**admins connected earlier must reconnect once**).
- **#1374/#1377/#1424** — completion rate vs Steam unreconcilable.
  `games_get_steam`'s `delisted` list exposes the excluded population
  (rule at `api/apps/games/internal/services/steam.go`).
- **#1453** — trains had no MCP tools. Added `trains_search_stations` and
  `trains_search_journeys`.
- **#1459** — the GTFS import reported nothing about translations.
  **A fixture written to match the code proves only that the code matches
  itself.**
- **#1397** — no live journey state. `trains_get_journey_detail` wraps
  `GetJourneyDetail`; current overlay only, no history.
- **#1554** — `prom_query` worked while `api`/`web` were never scraped.
  `TargetMissing` fires on `absent(up{job=...})`. **Answering the query you
  thought to ask is not coverage**; check that a new metric arrived.
- **#1616** — the lint checks secret names, not values; a malformed
  `OAUTH_OIDC_PRIVATE_KEY` crashed api at boot. `deploy-kamal` now runs
  `openssl rsa -check` on it before deploying (#2412).
- **#1818** — a slow job measured only end to end.
  `job_phase_duration_seconds` (`job_name`, `phase`) via
  `observability.ObserveJobPhase`, plus per-step Sentry spans. **Record phase
  splits when the steps exist, not when an incident forces it.**
- **#2034** — `get_failing_pull_requests` returned bare `{"configured":true}`:
  protojson drops empty lists, `claude/` PRs were filtered out, and pages were
  capped at 30. It now emits defaults, matches red-pr-repair's scope, pages,
  and errors on upstream failure. **Empty must look different from broken.**
- **#2226** — running trains showed "No live data" with no way to tell a
  missing realtime trip from a failed stop match. After the move to iRail
  ([engineering/integrations](integrations.md#back-trains-with-the-irail-api-instead-of-our-own-gtfs-pipeline)), `trains_get_irail_diagnostic` returns request, 429 and failure
  counts plus one train's raw iRail response.
- **#2365** — Kobo store-book progress never reached the library, with no
  error: the mirror dropped unmatched or 0% states silently.
  `books_list_kobo_store_books` lists each store book's library match and the
  last mirrored percent with its outcome (`mirrored`, `no_library_match`,
  `no_progress`, `not_newer`).
- **#2412** — every api boot rejected `OAUTH_OIDC_PRIVATE_KEY`, but
  `get_logs` showed `{"error": {}}`: the log tee marshalled `error`,
  `LogValuer` and group attrs as empty objects. They now keep their text. The
  cause was Kamal's env file escaping the PEM's newlines.
- **#2656** — MCP calls hit the request budget, but `get_logs` named only
  `/apps/mcp`. A tool call taking 5s or more now logs `slow MCP tool call`
  with the tool's name, its duration and whether its deadline expired.
- **#2674** — `/apps/mcp` POSTs held for the whole budget with no tool call,
  and nothing named what they carried. An MCP request taking 5s or more now
  logs `slow MCP request` with its JSON-RPC methods and response
  Content-Type.
