# Deploy: engineering

How services on the server are rolled out, and the decisions behind it.

## Intent

- One controller on the server replaces Kamal for every service, its own and off the shelf.
- CI builds, tests and pushes images, then publishes their versions; the server pulls and reconciles. An app rollout needs no SSH from CI.
- The controller is Go, runs as a systemd unit, talks to Docker Engine directly and embeds its own reverse proxy as the internal data plane.
- Tofu still provisions the host, networks, Postgres and monitoring; the controller owns only containers and proxy routes.

## Components

- **Controller**: polls the deploy repository, compares desired state with running containers and proxy routes, and reconciles in dependency order.
- **`compose.yaml`**: vanilla Compose for what a container is: image, env, limits, networks, health check. It still runs by hand with `docker compose`.
- **`deploy.yaml`**: sidecar config keyed by Compose service name for what Compose does not model: rollout mode, order, routes, retention, jobs. No image or env is repeated there.
- **Load**: Compose is resolved with `compose-go` (anchors, `${VAR}`, profiles, overrides), then `deploy.yaml` is overlaid. A check validates that both files name the same services and that routed services have ports and health checks.
- **Proxy**: a small Go reverse proxy inside the controller, internal behind agentgateway, which keeps public TLS and sign-in. The controller owns its route table: a service's routes point at its healthy container, never at a stopped or failed one.
- **Tofu**: still runs from CI over SSH after the VPN, writes host files, the controller unit and its config atomically, installs the unit, and never starts, stops or routes service containers.
- **Secrets**: managed in the GitHub `production` Environment. A checked-in manifest maps each secret name to the service variables that need it; a CI job renders per-service files and writes them over the same SSH path, on `main` and on manual workflow dispatch.

## Constraints

- The controller is the only thing that creates, starts, stops or routes service containers. Tofu-managed containers (Postgres, monitoring) are labelled and left alone.
- A rollout pulls the image, starts a candidate, waits for its health check, switches its routes, drains the old container, then stops it. Old containers and images are retained for rollback; a failed candidate leaves the old container serving and routed.
- State lives in container labels and proxy state, so a controller restart, crash or host reboot converges from what is running. One reconcile runs at a time; a newer desired state abandons the stale plan; unchanged services are not touched.
- Routes are declared per service and share the controller's proxy. Deploying one service changes only its routes; removing a service removes its routes; rollback restores both container and route. The proxy forwards requests unchanged and listens only on internal Docker networks, so it adds no public surface or identity headers. Its routes rebuild from running containers on start.
- Ordering is explicit (depends on, order, or waves), not workflow job order. Gateway's fixed public port cannot run beside its old container: it is checked on a temporary port, then swapped with rollback and a brief gap accepted, because it changes rarely. Proxy-fronted services roll without a gap.
- Every app keeps its own Docker network and joins only its pair networks; the controller reproduces the same attachments and aliases as today's boot hooks, and the candidate is healthy on them before it receives routes.
- Secrets live on the host in root-only, per-service files written atomically; only the manifest's names are in the repo. Values never enter Git, Compose files, image args or logs. A changed file's hash rolls only the services that use it; a secret rotated without a deploy is applied by dispatching the sync job.
- Migrations are one-shot jobs that run before the new version takes traffic, gated on schema version. A service never migrates itself on startup.
- Tofu host applies stay a CI push over the existing SSH path (through the VPN), the only deploy job that still uses it. CI applies Tofu before publishing versions that depend on it. Host file writes are atomic; the controller retries with backoff when config or secrets are incomplete, and tolerates a Tofu restart or reboot mid-rollout.
- Rollout runs and failures are visible in logs and Prometheus metrics; `status` and `rollback` work without SSH.

## Not

- Kubernetes, Nomad, Swarm or ArgoCD: the cluster overhead or maintenance-mode runtime is not justified on one host.
- A separate proxy process or public TLS/sign-in in the proxy: that stays agentgateway's job; the internal proxy is part of the controller.
- Parsing Compose ourselves: `compose-go` is the source of truth for what Compose means.
- Ruby or ERB in the deploy path; SSH agents or push deploys from CI.
- Per-service deploy files that repeat env and secret names.

## Direction

- Roll out the controller in stages: apps first, then proxy-fronted services, then gateway; Kamal, its configs and the Ruby gem are deleted once parity holds.
- Remove Kamal's `.kamal` hooks and secrets, `config/deploy.*.yml`, its proxy and secret-lint scripts, Makefile targets and workflow steps with it. The network, gateway cutover and self-update tests are ported to the controller, and old-api network attachments and lint guards are dropped.
- CI shrinks to building, pushing and publishing versions after Tofu applies; manual deploy and rollback commands become controller commands.
- An optional host lock or maintenance marker coordinates the rare Tofu host apply with an in-flight reconcile.

## Tried and rejected

- **doco-cd in Compose mode**: Go and pull-based, but Compose services are recreated with downtime; blue/green is not offered upstream and rolling is Swarm-only.
- **doco-cd with a single-node Swarm**: gives rolling out of the box, but Swarm is feature-frozen and forces network/routing changes.
- **docker-rollout, Changeover, new Go rollout daemons**: prove the algorithm, but shell or Python, push-only, unproven, or tied to another proxy. Their edge cases (drain, lock, crash recovery) are borrowed.
- **One file with `x-deploy` extensions**: Compose ignores them, but `compose config --format json` drops `x-*` and the file mixes runtime definition with shipping behavior; the sidecar stays separate.
- **Reusing Kamal or only its proxy**: its labels and rollout ideas informed this design, but its Ruby CLI, ERB, SSH push, per-service config duplication and the proxy's separate version and control surface are all replaced by one controller.
- **Tofu syncing secrets**: it would put values into plan, state and snapshots and couple rotations to host applies; a separate CI sync job keeps them out.
- **Controller pulling GitHub secrets**: GitHub secrets are write-only; polling metadata and triggering a workflow just to fetch them is contrived. A manual sync job keeps GitHub as the management UI without a host GitHub token.
- **SOPS/age or an external secret manager**: considered; neither beats the GitHub Environment for one operator once the sync job exists.
