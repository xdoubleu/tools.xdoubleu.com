# Deploy: engineering

How services on the server are rolled out, and the decisions behind it.

## Intent

- One controller on the server replaces Kamal for every service, its own and off the shelf.
- The public repo (`xdoubleu/platform`) builds, tests and publishes public app images to the provider's public registry; a private repo holds infrastructure, deploy workflows and operational docs, manages production secrets in Infisical, builds private service images to the provider's private registry, and deploys by digest. An app rollout needs no SSH from CI once the controller runs.
- The controller is Go, runs as a systemd unit, talks to Docker Engine directly and embeds its own reverse proxy as the internal data plane.
- Tofu provisions the host, networks, Postgres, monitoring and the controller unit; the controller owns only service containers, proxy routes and the images on the host.
- Secrets live in Infisical; CI renders and writes per-service files to the host.

## Components

- **Controller**: polls the deploy repository, compares desired state with running containers and proxy routes, and reconciles in dependency order.
- **Registry**: provider-native public and private image registry (GHCR). Public packages hold app images built by the public repo's CI; private packages hold service images built by the private deploy repo's CI. Services deploy by digest; no moving tags and no registry service on the host.
- **Repositories**: the fresh public `xdoubleu/platform` repo holds app/shared code, product docs, public CI and public app images. The private deploy repo holds `infra/`, deploy workflows, operational docs, private service images and the `production` environment; public main dispatches it with a dedicated GitHub App/token.
- **`compose.yaml`**: vanilla Compose for what a container is: image, env, limits, networks, health check. It still runs by hand with `docker compose`.
- **`deploy.yaml`**: sidecar config keyed by Compose service name for what Compose does not model: rollout mode, order, routes, retention, jobs. No image or env is repeated there.
- **Load**: Compose is resolved with `compose-go` (anchors, `${VAR}`, profiles, overrides), then `deploy.yaml` is overlaid. A check validates that both files name the same services and that routed services have ports and health checks.
- **Proxy**: a small Go reverse proxy inside the controller, internal behind agentgateway, which keeps public TLS and sign-in. The controller owns its route table: a service's routes point at its healthy container, never at a stopped or failed one.
- **Tofu**: still runs from CI over SSH after the VPN, writes host files, the controller unit, config and binary atomically, installs the unit, and never starts, stops or routes service containers. The controller binary is built externally and written over the same path; it stays in the deploy repo until it moves to a repo of its own.
- **Secrets**: stored in Infisical. A checked-in manifest maps each secret name to the service variables that need it; a CI job reads the manifest's names with a CI-only service token, renders per-service files and writes them over the same SSH path, on `main` and on manual workflow dispatch.

## Constraints

- The controller is the only thing that creates, starts, stops or routes service containers. Tofu-managed containers (Postgres, monitoring) are labelled and left alone.
- The controller is the only pruner of its containers and images. Host cleanup no longer prunes all Docker images and containers by age.
- The host keeps the current and previous version of a service; rollback restores the previous version. Provider registry package retention stays explicit outside the host.
- A rollout pulls the image, starts a candidate, waits for its health check, switches its routes, drains the old container, then stops it. Old containers and images are retained for rollback; a failed candidate leaves the old container serving and routed.
- State lives in container labels and proxy state, so a controller restart, crash or host reboot converges from what is running. One reconcile runs at a time; a newer desired state abandons the stale plan; unchanged services are not touched.
- Routes are declared per service and share the controller's proxy. Deploying one service changes only its routes; removing a service removes its routes; rollback restores both container and route. The proxy forwards requests unchanged and listens only on internal Docker networks, so it adds no public surface or identity headers. Its routes rebuild from running containers on start.
- Ordering is explicit (depends on, order, or waves), not workflow job order. Gateway's fixed public port cannot run beside its old container: it is checked on a temporary port, then swapped with rollback and a brief gap accepted, because it changes rarely. Proxy-fronted services roll without a gap.
- Every app keeps its own Docker network and joins only its pair networks; the controller reproduces the same attachments and aliases as today's boot hooks, and the candidate is healthy on them before it receives routes.
- Secrets live on the host in root-only, per-service files written atomically; only the manifest's names are in the repo. Values never enter Git, Compose files, image args or logs. A changed file's hash rolls only the services that use it; a secret rotated without a deploy is applied by dispatching the sync job.
- The secrets token lives only in CI, never on the host; sync needs no controller, gateway or app running.
- Migrations are one-shot jobs that run before the new version takes traffic, gated on schema version. A service never migrates itself on startup.
- Tofu host applies stay a CI push over the existing SSH path (through the VPN), the only deploy job that still uses it. CI applies Tofu, including the controller unit, before pushing images, and pushes before publishing a version that references them. Host file writes are atomic; the controller retries with backoff when config or secrets are incomplete, and tolerates a Tofu restart or reboot mid-rollout.
- Image push and pull paths never traverse the controller proxy, agentgateway or Pocket ID: CI pushes to the provider registry, and the server pulls public app digests and private service digests using root-only pull credentials where needed.
- A Tofu host apply takes a host maintenance marker first; the controller defers reconciles while it is present and resumes after it is cleared.
- A reboot, crash or snapshot restore on the same disk needs no CI: secret files, controller binary and container labels persist and the controller converges. A fresh or empty disk, or a snapshot older than the desired state, is recovered by a CI recovery workflow that pulls the currently desired image digests from the provider registry and re-syncs secrets; the desired state lives in the private deploy repo.
- The bootstrap roots stay outside everything the controller deploys or routes and must be reachable when the host is empty or broken: the public source and private deploy repos (GitHub for now), the provider image registries, Infisical, Cloudflare tunnel, VPN, DNS and Access, Hetzner's API and console, and the operator's laptop checkout. Tofu-managed host services and the controller artifact come from these, never from controller-managed images.
- A future self-hosted deploy repo stays outside the controller-managed set and has a cached desired state and out-of-band fallback; the git host is never a service the controller rolls out.
- Pocket ID's config apply reaches Pocket ID internally and takes icons from the repo, so it is not needed to bring Pocket ID, the gateway or an app up. Its three privileged clients are created by a one-time bootstrap script, with secrets in Infisical.
- Rollout runs and failures are visible in logs and Prometheus metrics; `status` and `rollback` work without SSH.

## Not

- Kubernetes, Nomad, Swarm or ArgoCD: the cluster overhead or maintenance-mode runtime is not justified on one host.
- A separate proxy process or public TLS/sign-in in the proxy: that stays agentgateway's job; the internal proxy is part of the controller.
- Parsing Compose ourselves: `compose-go` is the source of truth for what Compose means.
- Ruby or ERB in the deploy path; SSH agents or push deploys from CI.
- Per-service deploy files that repeat env and secret names.
- Mutable image tags: services deploy by digest.

## Direction

- Cut over to the split now: fresh public repo with clean history for app/product code and public app images; private deploy repo for infrastructure, deploy workflows, operational docs and private service images, with production secrets in Infisical. Verify the secret sync and no-op deploy on the existing Kamal/Compose setup before switching triggers.
- Roll out the controller in stages: apps first, then proxy-fronted services, then gateway; Kamal, its configs and the Ruby gem are deleted once parity holds.
- Remove Kamal's `.kamal` hooks and secrets, `config/deploy.*.yml`, its proxy and secret-lint scripts, Makefile targets and workflow steps with it. The network, gateway cutover and self-update tests are ported to the controller, and old lint guards are dropped.
- CI shrinks to building, pushing and publishing versions after Tofu applies; manual deploy and rollback commands become controller commands.
- The controller binary moves to its own repo once it proves stable; that repo and its CI become another external bootstrap root.

## Tried and rejected

- **doco-cd in Compose mode**: Go and pull-based, but Compose services are recreated with downtime; blue/green is not offered upstream and rolling is Swarm-only.
- **doco-cd with a single-node Swarm**: gives rolling out of the box, but Swarm is feature-frozen and forces network/routing changes.
- **docker-rollout, Changeover, new Go rollout daemons**: prove the algorithm, but shell or Python, push-only, unproven, or tied to another proxy. Their edge cases (drain, lock, crash recovery) are borrowed.
- **One file with `x-deploy` extensions**: Compose ignores them, but `compose config --format json` drops `x-*` and the file mixes runtime definition with shipping behavior; the sidecar stays separate.
- **Reusing Kamal or only its proxy**: its labels and rollout ideas informed this design, but its Ruby CLI, ERB, SSH push, per-service config duplication and the proxy's separate version and control surface are all replaced by one controller.
- **A registry on the host (Zot)**: another stateful service to run, secure, back up and prune; the provider's public app and private service registries cover the split and move with a provider switch.
- **`registry:2`**: garbage collection needs an offline read-only pass, which does not fit pruning after a rollout.
- **Harbor**: Postgres, Redis and scanners to run for one host.
- **CI uploading tarballs for the controller to load**: loses digest addressing, layer dedupe and standard push tooling, and couples pushes to the controller being up.
- **Tofu syncing secrets**: it would put values into plan, state and snapshots and couple rotations to host applies; a separate CI sync job keeps them out.
- **Secrets in GitHub Environments**: write-only, so the controller could not read a value, and coupled to GitHub; Infisical's free tier gives CI a scoped read token.
- **SOPS/age or a vault hosted on the server**: neither beats a hosted secrets manager for one operator; a self-hosted vault would be another stateful service on the host it bootstraps.
