# Platform: engineering

How Platform is built, and the technical decisions behind it.

## Constraints

- Identity is always on: the platform owns users, roles, app grants, family, agent accounts and the authorization server.
- Other repos of the owner join by registering with the board and monitoring, never by importing platform code. Each keeps its own sign-in.

## Not

- An app switch or per-app deploys: every app ships in one build.

## Direction

- Co-locate each app: its backend, frontend and protos in one folder, with the same kit / platform / apps tiers on both sides, so a change touches one tree and the web can't import across apps. Moves happen one app per PR, only for apps with no open task, smallest first.

## Tried and rejected

So nothing here is tried again without a new reason.

**Architecture**

- Kubernetes: the cluster's own footprint eats the box, for one operator.
- Module federation or a package per app: runtime and versioning cost for one consumer.
- A second service for the platform tier: migration isolation already bounds the blast radius.
- Raising the write timeout: every handler would hang longer on a stalled dependency, and the cut would still be silent.

**Auth**

- An external identity provider: agents would be apps, not principals, and sign-in would depend on another service.
- The unmaintained upstream fosite or Hydra's in-tree copy: silent advisories and untrackable releases.
- A userinfo endpoint: ID-token claims suffice.
- Making the service role an admin: one injected prompt could escalate.

**CI**

- Whole-file thresholds or a hosted coverage service: misleading, and outages blocked every merge.
- Hand-computed cache keys shared across jobs: they silently never hit.

**Data**

- Exported methods for every cross read: round trips or duplicated aggregation for no ownership gain.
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
