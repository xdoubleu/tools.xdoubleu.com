# ADR-0024: PostHog Cloud (EU) for product analytics + session replay, no consent gate

- Status: Accepted; [ADR-0034](adr-0034-vite-spa-served-by-the-api.md) moved the Next.js wiring: `web/src/instrument.ts` initializes it and the api serves the runtime env at `/env.js`.
- Issues: #1638 (part of epic #1637)
- Affects: `web/src/instrument.ts`, `web/components/SWRProvider.tsx`, `web/lib/env.ts`, `api/internal/platform/spa/`, `web/app/settings/page.tsx`, `proto/auth/v1/auth.proto`, `api/internal/platform/account/auth_handlers.go`, `config/deploy.api.yml`, `.kamal/secrets`, `.github/workflows/main.yml`

## Context

The original Web Vitals beacon (ADR-0022) was aggregate-only; it can't show where users get
stuck. Epic #1637 wants a scheduled routine to mine per-user events and replays
for friction. Every family member is an individual account (ADR-0008).

## Decision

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
  page-speed alert, if wanted, is a PostHog insight alert to the factory (ADR-0065).
- **Custom events** go through `web/lib/analytics.ts` `track()`.
- **Runtime env via `window.__ENV__`** (like `getSentryDsn()`), not build-time
  `NEXT_PUBLIC_*`. `POSTHOG_KEY` is listed under `env.secret:` (like
  `SENTRY_DSN_WEB`); `POSTHOG_HOST` is `env.clear:`
  (`https://eu.i.posthog.com`).

## Alternatives considered

- **Self-hosted** — another service to run for a personal-scale app.
- **`NEXT_PUBLIC_*` vars** — inconsistent with the runtime-env pattern.
- **Consent gate / opt-out / privacy policy** — explicitly out of scope (#1637).
- **Anonymous only** — loses per-person, cross-device correlation.

## Consequences

- `GetCurrentUserResponse.user_id` is public contract; use it as the stable
  user id.
- PostHog is a third-party browser dependency; a missing key means no analytics,
  not an error.
- Replay records everything default masking doesn't redact, including `health/`.

## Revisit when

A non-family user is onboarded (privacy policy/opt-out), or `health/` needs more
masking.
