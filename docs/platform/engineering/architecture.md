# Architecture

How the platform is put together and shipped.

## Intent

- One Go binary serves every app over ConnectRPC and serves the web build. There is no Node service: the web app is a client-rendered SPA (Vite, React Router), so a second runtime only added memory, deploy ordering and build time.
- One image, deployed with Kamal to one small VPS. Server config lives beside the code.
- Code sits in three tiers: kit (domain-free toolkit), platform (identity, MCP, observability, factory host) and apps. Kit imports nothing, platform only kit, apps both; only the wiring imports an app. A lint enforces it.
- Apps are hexagonal: Connect handlers and MCP tools are two adapters over the same services, with no logic of their own. Services depend on ports they declare and import no transport or database package. Cross-app calls go through a port the consumer declares, using domain types.
- Each app owns its database schema and migrations. A failing app migration disables that app and boot continues; platform migrations stay fatal.

## Constraints

- Every request has a deadline below the server's write timeout, so a handler that runs out still answers with its error instead of being cut silently. Longer routes are listed explicitly; work that can't fit runs as a job.
- An app with one read and no schema is platform's job, not an app.

## Not

- Kubernetes: the cluster's own footprint eats the box, for one operator.
- Module federation or a package per app: runtime and versioning cost for one consumer.
- A second service for the platform tier: migration isolation already bounds the blast radius.
- Raising the write timeout: every handler would hang longer on a stalled dependency, and the cut would still be silent.
