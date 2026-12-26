# Platform: engineering

How Platform is built, and the technical decisions behind it.

## Constraints

- Identity is always on. Pocket ID owns sign-in, app permissions and agent clients; the platform checks its tokens and links them to its own user records.
- An app is one group in Pocket ID for people, and one read and one write permission for clients acting for a person or as an agent. A missing group or permission means no access.
- An agent that acts without a person signed in is a Pocket ID client of its own; the platform records which person it acts for.
- Tokens are short-lived, since a withdrawn permission lasts until its token expires.
- Family is a convenience built on top of identity, not part of it: identity works without it.
- One app is one permission, however many navigation entries it has.
- An app keeps the address it has: moving it loses the installed icon, the session and unsent offline changes. A new app gets its own hostname.
- MCP clients identify themselves with a metadata document, and only approved ones get in.
- Other repos of the owner join by registering with the board and monitoring, never by importing platform code. Each keeps its own sign-in.

## Not

- An app switch or per-app deploys: every app ships in one build.

## Direction

- Co-locate each app (layout in [engineering](../engineering.md#code-layout)).
- Agents authenticate with the Workload Authorization Grant once the draft settles and Pocket ID accepts it. Until then the platform checks the factory's job tokens itself.

## Tried and rejected

So nothing here is tried again without a new reason.

**Architecture**

- Kubernetes: the cluster's own footprint eats the box, for one operator.
- Module federation or a package per app: runtime and versioning cost for one consumer.
- A second service for the platform tier: migration isolation already bounds the blast radius.
- River for the job queue: checked, and it did not fit.
- Raising the write timeout: every handler would hang longer on a stalled dependency, and the cut would still be silent.

**Auth**

- An authorization server of our own: a large, security-critical part to maintain for what Pocket ID does.
- Grants of our own beside identity-provider groups: two permission systems to keep in sync.
- Family as an identity-provider group: only an admin manages groups.
- The unmaintained upstream fosite or Hydra's in-tree copy: silent advisories and untrackable releases.
- A userinfo endpoint: ID-token claims suffice.
- Making the service role an admin: one injected prompt could escalate.

**CI**

- Whole-file thresholds or a hosted coverage service: misleading, and outages blocked every merge.
- Hand-computed cache keys shared across jobs: they silently never hit.

**Data**

- Apps reading each other's tables: a schema change in one breaks another unseen.
- One shared schema: loses per-app ownership of migrations.

**Deploy**

- Pushing to `main` directly.

**Observability**

- A hand-rolled time-series store or Grafana dashboards: rarely opened, costly to keep.
- Self-hosted analytics: another service at personal scale.
- New tools-apps wrappers for vendor data: each action needs our own tool and costs context.

**Offline**

- Background Sync: not in iOS Safari.
- Caching API responses in the worker: POST bodies can't be cache keys.
- An idempotency-key table: a cleanup job, and offline rows still couldn't reference each other.
- Conflict UI: more than one family's data needs.

**Web UI**

- Documented but unchecked rules: the code drifted from them.
