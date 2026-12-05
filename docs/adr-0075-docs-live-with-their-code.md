# ADR-0075: Docs live with the code they govern; an ADR records a decision

- Status: Accepted
- Issues: T-901
- Affects: `docs/`, `docs/README.md`, `scripts/adr_new.sh`, `AGENTS.md`
- Changes: [adr-0056](adr-0056-components-not-a-self-hostable-platform.md) (which docs travel with a component)

## Context

`docs/` had grown to 72 ADRs. Many recorded no decision with lasting
alternatives: feature wiring (the movies MCP tools, adr-0058), a single business
rule (how delisted games count, adr-0018), or history of something already
superseded (adr-0011). The code is the spec, so those are specs filed as ADRs.
T-741 splits wardcase, factory-runner and identity into their own repos, which
forces the question of where each document lives.

## Decision

**An ADR records a choice that is hard to reverse, has real alternatives, and
which a future agent might otherwise undo.** Everything else goes elsewhere: a
business rule to a code comment or test at the rule's site, feature wiring to
the code, history to git.

- **Sort each ADR** (the result is `docs/README.md`'s redirect list):
  - keep the decision
  - shrink a lone rule to its code site
  - fold a per-app instance into the one decision it refines
  - delete superseded history, leaving no stub file
- **Across repos.** An ADR lives in the repo whose code it governs and moves
  with it, keeping its number. tools.xdoubleu.com holds the cross-repo
  decisions and the repo map. A moved or removed ADR leaves no stub; the
  redirect list in `docs/README.md` is the one lookup.
- **Conventions travel as marketplace plugins, not a docs repo:** a job's VM
  sees only its own repo. A generic workflow convention lives in the plugin that
  enforces it — concise-docs-and-comments in `doc-budgets`, task-lifecycle and
  feature-review-policy in `task-lifecycle`. Factory-specific
  unattended-agent-trust moves with the factory. Repo-specific ones
  (hexagonal-apps, database-queries, deploy-secrets, mcp-gap-first,
  ui-standards) stay here.

## Alternatives considered

- **Keep every ADR where it is** — a repo split copies or breaks the ones that
  belong to the extracted code.
- **A separate docs repo** — a job's VM would not see it, so the conventions it
  must follow would not travel with it.
- **Stub files for moved or removed ADRs** — a stub is a doc with no decision;
  the redirect list gives the same lookup with one file to keep.

## Consequences

- New ADRs are held to the bar by `docs/TEMPLATE-adr.md` and the reminder in
  `make adr/new`; the external `doc-budgets` plugin can enforce it at review.
- A repo split carries its ADRs, and this repo's redirect list records where
  each removed or folded one went.

## Revisit when

A component's docs are needed outside its repo, or the plugin cannot carry a
convention a job must follow.
