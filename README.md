# tools.xdoubleu.com

[![Main Workflow](https://github.com/xdoubleu/tools.xdoubleu.com/actions/workflows/main.yml/badge.svg)](https://github.com/xdoubleu/tools.xdoubleu.com/actions/workflows/main.yml)
[![License: GPL v3](https://img.shields.io/badge/License-GPLv3-blue.svg)](LICENSE)

A monorepo for the owner's own web tools: one Go 1.27 service per app,
React Router server-rendered pages that work without JavaScript, PostgreSQL,
and Pocket ID sign-in. Each app has its own container, address, database, gateway
key and CI/CD. Architecture, commands and conventions live in
[AGENTS.md](AGENTS.md).

## Apps

- **Polls** (`polls.xdoubleu.com`) — date polls that friends answer without an account.
- **Trains** (`trains.xdoubleu.com`) — SNCB/NMBS journey planner with live delays and re-planning.
- **Todos** (`todos.xdoubleu.com`) — task list with Inbox, Today, Upcoming, projects, labels, subtasks and quick add; also holds the shared Factory board as a project.
- **Family** (`family.xdoubleu.com`) — who belongs together, managed by the people themselves; apps share with the family.
- **Connections** (`connections.xdoubleu.com`) — accounts at other services (GitHub, Sentry, Steam) and the mail apps send; web push goes through the shared push service.
- **Games** (`games.xdoubleu.com`) — Steam backlog tracker: library sync, achievements, completion progress, favourites and live updates.
- **Movies** (`movies.xdoubleu.com`) — films and series backlog: search TMDB, add in one tap, track want/watching/watched/dropped.
- **Food** (`food.xdoubleu.com`) — recipes, weekly meal plan and shopping list in one merged app with one grant and a navigation entry per part.
- **Feeds** (`feeds.xdoubleu.com`) — RSS and newsletter reader with a unified timeline, filter rules and a per-feed inbound email address.
- **Books** (`books.xdoubleu.com`) — library and e-reader companion: metadata sync, uploads converted for Kobo, reading position and Kobo sync; the Kobo setup helper is a macOS menu-bar app built into Books.
- **Alerts** (`alerts.xdoubleu.com`) — headless alert bridge: rules from repo config route Alertmanager, Sentry and PostHog alerts to the Todos board and web push, with a delivery log and issue signals.
- **Learning paths** (`learningpaths.xdoubleu.com`) — ordered modules of checkable items and resources; reminders are written directly to Todos, with no Todoist connection.
- **Taste** (`taste.xdoubleu.com`) — picks across books, feeds, games, movies, series and podcasts; talks to other apps with per-pair keys, where using Taste is the permission.

The owner also runs Open WebUI at `ai.xdoubleu.com` and Pocket ID at
`id.xdoubleu.com`; Pocket ID's **My apps** page is the landing page. MCP clients
connect to `mcp.xdoubleu.com`, one address serving every app's tools with
Pocket ID OAuth and per-app rights. The old combined server at
The old combined server at `tools.xdoubleu.com` is retired.

## Quick Start

```bash
docker-compose up -d                 # local Postgres (tests create their schemas)
make -C apps/polls test              # one app
npm run dev -w platform/web          # page server dev on :3100 (set API_URL)
make test                            # all Go tests
cd web && npm test                   # web tests
make -C apps/<app> test              # one app's Go and web tests
make -C apps/<app> lint              # one app's linters
make lint/docs                       # doc budgets and paths
```

Full command list: [AGENTS.md](AGENTS.md#commands). Run `make lint/fix` before
committing web or Go changes.

## Deploy Overview

Every push to `main` runs CI and then deploys what changed with Kamal. Each app
is built, pushed and deployed from `config/deploy.app.yml` for its own files or
for shared changes; the gateway, Pocket ID and Open WebUI use their own
`config/deploy.*.yml`. OpenTofu in `infra/` provisions the host
and monitoring, Pocket ID's groups and clients are applied from
`infra/pocket-id/` (except the three privileged clients made by hand; see the
[runbook](infra/pocket-id/README.md)), and Cloudflare's tunnel and VPN settings
are set by hand as written in `infra/cloudflare/README.md`.

- **Gateway:** agentgateway is the only public entry point for app addresses:
  it terminates TLS, signs people in with Pocket ID and applies per-app rights.
  `kamal-proxy` is internal and only picks the healthy container per app.
- **Identity:** Pocket ID owns people, groups and clients; its "My apps" page is
  the landing page. Apps store Pocket ID's user ID and have no sign-in, session
  or token code. Each app has its own database user and gateway key.
  App-to-app calls use static `*_KEY` values derived from `APPS_KEY` by
  `scripts/app_keys.sh` (`config/app-keys.json`), never Pocket ID client
  credentials. Shared email secrets (`RESEND_API_KEY`, `EMAIL_FROM`,
  `EMAIL_INBOUND_*`) are unprefixed; app-specific secrets carry the app prefix.
- **Networks:** each app runs on its own Docker network and joins only the pair
  networks it needs. Open WebUI and monitoring have networks of their own; no
  app can reach monitoring or SSH, and Prometheus and Alertmanager require
  credentials on their HTTP endpoints. Private things stay behind the Cloudflare
  VPN; internal apps and SSH use private hostnames there, with Grafana as the
  shared internal observability view. Public apps expose `/healthz` through the
  gateway without sign-in so monitoring tests the whole way in.
- **Storage:** uploads and files go to private R2 buckets, each with a fixed
  bucket name in its deploy config, the shared R2 endpoint and its own key;
  private files are never served through the CDN. Books' browser preview needs a
  `GET`/`HEAD` CORS rule for `https://books.xdoubleu.com` on its bucket.
- **Web:** plain HTTP per app, with generated OpenAPI and web types. React
  Router renders pages on the server and they work without JavaScript. Dates
  are shown as dd/MM/YYYY in the visitor's timezone, or UTC without JavaScript.
- **Alerts:** Alerts receives Alertmanager, Sentry and PostHog alerts, matches
  them against rules, lands them on the Todos board and sends urgent ones to the
  owner's devices by web push. It keeps a delivery log and collects issue
  signals. Cloudflare sends its own tunnel and deploy-key warnings by mail.
- **Mail:** Resend sends app mail and Pocket ID's sign-in mail using the shared
  `RESEND_API_KEY`/`EMAIL_FROM`. Per-feed newsletter addresses use Resend
  inbound: add a receiving domain (for example `mail.xdoubleu.com`) with its
  MX/TXT records, register the webhook
  `https://feeds.xdoubleu.com/email/inbound` for `email.received`, set
  `EMAIL_INBOUND_SECRET`, and set `EMAIL_INBOUND_DOMAIN`. Either unset disables
  newsletter addresses.
- **Analytics:** PostHog Cloud EU records page use and session replay to see
  whether pages need redesign, with a passive disclosure; someone without an
  account is never recorded. It needs `POSTHOG_KEY`.
- **Deploy secrets:** named in three agreeing places (`.kamal/secrets`,
  `.github/workflows/main.yml` and the deploy configs; `make
  lint/kamal-secrets` checks them), kept in GitHub's `production` environment
  and never in PRs or tfvars. Connections' GitHub and Sentry OAuth apps use
  callbacks `https://connections.xdoubleu.com/callback/github` and
  `.../callback/sentry`.
- **Local sandbox:** each worktree gets its own test database; `make test`
  migrates first. See [apps/AGENTS.md](apps/AGENTS.md) before running Go tests
  directly.

## Contributing

[AGENTS.md](AGENTS.md) is the shared contract for any coding agent.

## Agent Infrastructure

Agents run through [wardcase](https://github.com/xdoubleu/wardcase), which
supplies the harness, plugins and MCP servers from the device config. The repo
keeps only `.agents/`: `repo.json` (gates, board, ops) and an optional
`wardcase.toml`. The legacy factory app, routines and runner are paused and
being retired while the platform is finished; the board lives in Todos and a
separate controller returns later.

Both follow [task lifecycle](AGENTS.md#task-lifecycle).
