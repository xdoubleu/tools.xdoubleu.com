# ADR-0078: Wardkeep is the factory core, a module the api imports

- Status: Accepted
- Issues: T-345, T-346
- Affects: `wardkeep/`, `api/internal/platform/factory/`, `.golangci.yml`, `scripts/ci_changes.sh`

## Context

[adr-0056](adr-0056-components-not-a-self-hostable-platform.md) makes the factory a standalone local app, usable without tools.xdoubleu.com. Its board rules lived inside the api, tangled with Postgres, auth and transport.

## Decision

- **One product, two layers.** Wardkeep is the product: a board, jobs and a runner. Its engine is the Go module `tools.xdoubleu.com/wardkeep` (models, columns, the Ready guard, task ids, jobs and chats), behind `Store` ports and an `Actor` (human browser, agent or job). The product imports the engine; the engine never imports the product. depguard `factory-core` enforces it: `wardkeep/` imports only itself and wardcase.
- **The api is one host.** `api/internal/platform/factory` keeps the Postgres store, auth, GitHub, Slack, transport and wiring, and imports `wardkeep` through `replace tools.xdoubleu.com/wardkeep => ../wardkeep`. One copy of the board rules, used by the api from the start.
- **Three setups** share that engine: the hosted api (tools.xdoubleu.com), a local app with its own store, and a local app synced to a server for remote control.
- **The runner hands work to wardcase.** The engine decides what runs and where; wardcase runs the harness in its VM. wardcase never imports Wardkeep.
- **Errors cross the port as `wardkeep/storage` sentinels**; the api's `kit/database` errors are those values.
- The module is Apache-2.0 per adr-0056 once it moves to its own repo.

## Alternatives considered

- **Its own repo now** — a cross-repo version bump for every board change while only the api consumes it.
- **Leave it in the api's `internal/`** — nothing outside the api can import it, so a local app cannot reuse the rules.
- **A `wardroom/` module for the product** — the name is Wardkeep; the product and engine are layers, not modules, until a second host exists.

## Consequences

- Packages the api imports are exported (`wardkeep/models`, `wardkeep/services`, `wardkeep/storage`), so they are not `internal/`.
- `wardkeep/` changes run the api jobs, and the api image build copies it.
- Lint and tests of `wardkeep/` run inside the api workflow.

## Revisit when

A second host (the local app) needs the module without the monorepo: then extract it to its own repo.
