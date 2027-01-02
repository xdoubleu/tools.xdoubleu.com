# tools.xdoubleu.com

[![Main Workflow](https://github.com/xdoubleu/tools.xdoubleu.com/actions/workflows/main.yml/badge.svg)](https://github.com/xdoubleu/tools.xdoubleu.com/actions/workflows/main.yml)
[![License: GPL v3](https://img.shields.io/badge/License-GPLv3-blue.svg)](LICENSE)

A monorepo for the owner's own web tools: one Go 1.27 service per app,
React Router server-rendered pages where the app has pages, PostgreSQL, and
Pocket ID sign-in. Each app has its own container, address, database, gateway
key and CI/CD. Intent lives in [docs/](docs/README.md); architecture, commands
and conventions live in [AGENTS.md](AGENTS.md).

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
`tools.xdoubleu.com` is retired.

## Quick Start

```bash
docker-compose up -d                 # local Postgres (tests create their schemas)
make -C apps/polls test              # one app
npm run dev -w common/web/server          # page server dev on :3100 (set API_URL)
make test                            # all Go tests
cd common/web/ui && npm test         # web tests
make -C apps/<app> test              # one app's Go and web tests
make -C apps/<app> lint              # one app's linters
make lint/docs                       # doc budgets and paths
```

Run `make hooks` once per clone to install the real git pre-commit hook
(changed-area lint via `make lint/precommit`). Full command list:
[AGENTS.md](AGENTS.md#commands). Run `make lint/fix` before committing web or Go
changes.

## Deploy Overview

The public repo holds app/shared code, product docs, public CI and public app
images; a private deploy repo holds infrastructure, deploy workflows,
operational docs and private service images, with production secrets managed
in Infisical.
Provider-native public and private registries hold the images, deployed by
digest; no registry service runs on the host. Kamal keeps deploying until the
host deploy controller replaces it. OpenTofu provisions the host, networks,
Postgres and monitoring; Pocket ID's groups and clients come from
`infra/pocket-id/`, and Cloudflare's tunnel and VPN settings are set by hand as
written in `infra/cloudflare/README.md`. Architecture lives in
[docs/](docs/README.md), commands and conventions in [AGENTS.md](AGENTS.md),
and host operations in `infra/README.md`.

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

## Contributing

[AGENTS.md](AGENTS.md) is the shared contract for any coding agent.

## Agent Infrastructure

Coding and agent sessions run in a NixOS Linux VM on the owner's Mac, deployed
locally and configured from the `nix-config` repo, with Claude Code, OpenCode,
Open Terminal, Tether and per-session containers inside; Open WebUI stays on
the server and VS Code attaches over SSH. Each project keeps its own `flake.nix`
as the toolchain source. The repo keeps `.agents/`: `repo.json` (gates, board,
ops) and session config; tasks follow [task lifecycle](AGENTS.md#task-lifecycle).
Wardcase is retired once the VM replaces its remaining job sandbox role.
