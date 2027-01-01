# infra

OpenTofu for the Hetzner VPS: firewall, OS hardening (`harden.sh`), Postgres, networks and the monitoring accessories. The server itself is created by hand.

## Decisions

- **Tofu provisions the host; Kamal deploys the apps and Open WebUI, Compose runs the runtime stack.** Each app is its own container built from `platform/web/Dockerfile` and deployed with `config/deploy.app.yml` (`APP=<app>`); Open WebUI has its own Kamal config. Gateway, Pocket ID and pocket-id-proxy run as a host Compose stack (`infra/runtime/`) with a systemd timer, deployed by `scripts/deploy_runtime.sh`. CD builds and deploys only changed apps/services, under one host lock; a new app needs `cmd/<app>` and a line in `config/app-keys.json`. App secrets live only in the `production` Environment, never as tfvars.
- **SSH only answers over the VPN** (`infra/cloudflare/`), for deploys too. People sign in to it with their Cloudflare account, not with Pocket ID. Hetzner's console is the way in when the VPN is down. Deploys join with a Cloudflare service token (`CLOUDFLARE_DEPLOY_CLIENT_ID`, `CLOUDFLARE_DEPLOY_CLIENT_SECRET`) that lasts a year; without it a deploy stops and names the key.
- **Apply runs in CI with no approval and no PR-time plan.** A plan needs production credentials, which a PR can't reach. `infra-apply` snapshots the VPS, applies, rebuilds from the snapshot on failure (lossy, accepted: a broken `harden.sh` has no clean undo) and keeps the newest 5 snapshots.
- **Backups:** there is no scheduled database backup. Hetzner's server backups plus a fresh copy before any risky database change are the recovery plan.
- **State lives in its own R2 bucket** matching `versions.tf`, with a token scoped to it, separate from every app bucket, so one leaked credential doesn't imply the other.
- **One clearly named R2 bucket per service**, each with its own scoped key: `pocket-id`, `open-webui` and `books`. Buckets share the account endpoint (`SERVICES_R2_ENDPOINT`; Books uses the same pattern), the bucket name is fixed in the deploy config, and private files are served by the app, never through the CDN.
- **The server updates itself.** Ubuntu's security updates, Docker and cloudflared install at 03:30 UTC; when one needs a reboot, it follows at 04:30. That is some minutes without apps. If the server stays away, Cloudflare mails (Tunnel Health Alert); if only an app does, Prometheus alerts through Alertmanager to the Alerts bridge and Web Push to the owner's devices. A new Ubuntu LTS only sends an email (weekly `release-upgrade-check` timer); release upgrades are too risky unattended on a single box.
- **Postgres is plain `postgres:17`**, loopback only (reached over an SSH tunnel) and on the `kamal` network for containers. Each app has its own database and user; it is Tofu-managed, not a Kamal accessory.
- **Containers are isolated.** The firewall keeps containers off SSH, monitoring runs on its own network, and every app has its own Docker network plus only the pair networks it needs (`config/app-networks.json`). Kamal still boots each app on `kamal` and its own network; the `post-app-boot` hook gives it its alias on its networks, attaches kamal-proxy and takes it off `kamal` once healthy, failing the deploy if not. The gateway and Postgres join every app network, Pocket ID joins the networks of the apps that call it, Prometheus joins only Alerts' network for scraping, the old api stays attached to Family and Todos, and Open WebUI keeps its own network (Postgres as `open-webui-db`, with kamal-proxy).
- **Monitoring is authenticated inside its network.** Prometheus and Alertmanager require credentials on their HTTP endpoints, from secrets written as root-only web config files; Grafana is an internal app on the monitoring network with its own datasource credentials and provisioned dashboards. Exporters stay read-only on the monitoring network, and no app joins it.
- **One public entry point.** agentgateway owns public TLS (host port 443), sign-in and rights; it forwards every hostname to the internal kamal-proxy, which publishes no ports and only chooses each app's healthy container. Pocket ID goes directly from agentgateway to its runtime container; Open WebUI passes through without a gateway session. `scripts/cutover_gateway.sh` moves an existing kamal-proxy behind the gateway during the deploy. `scripts/selfupdate_gateway.sh NEW_IMAGE` upgrades the gateway on the server with a temporary-port health check and automatic rollback if the new version is unhealthy after the swap.
- **The runtime stack recovers itself.** `runtime-compose.timer` (installed by `infra/runtime-setup.sh`) re-runs `docker compose up -d` in `/home/deploy/runtime` every 2 minutes and on boot; `scripts/deploy_runtime.sh` writes its env/secret files and updates the stack on deploy. `prometheus-compose.timer` does the same for the monitoring accessories.
- **No log pipeline.** TLS handshake errors aren't alerted; the blackbox probe of the origin covers a broken handshake.
- **Deploy secrets are Environment secrets, never Variables.** The repo is public and only secrets are masked. Names are listed in `.kamal/secrets`, the deploy workflow step (`deploy-apps.yml` / `main.yml`) and the deploy config; `make lint/kamal-secrets` checks they agree. GitHub rejects `GITHUB_*` names, hence `KAMAL_GITHUB_*`.

## Rebuilding the box

1. Hetzner Console: create the server (fsn1, Ubuntu LTS, CX23) with your SSH key. Root is used only by the first `harden.sh` run, which creates `deploy` and disables root SSH; if that run fails, run `harden.sh` by hand as root.
2. State: an R2 bucket matching `versions.tf`, a token scoped to it, `cp backend.hcl.example backend.hcl`. Every local `tofu` command needs `AWS_ACCESS_KEY_ID`/`AWS_SECRET_ACCESS_KEY` set to that token.
3. `cp terraform.tfvars.example terraform.tfvars`, fill it in (`deploy_ssh_public_keys` entries are paths or literal key text, never `$(cat …)`), `ssh-add` your key, then `tofu init -backend-config=backend.hcl && tofu apply`.
4. `bundle exec kamal setup -c config/deploy.open-webui.yml` once, to install kamal-proxy and start the first Kamal service; the gateway/Pocket ID stack is started by `scripts/deploy_runtime.sh`.
5. CI deploy key: an unencrypted ed25519 key whose public half goes in `deploy_ssh_public_keys`. Set the private half with `gh secret set KAMAL_SSH_KEY --env production < key`, not the web UI, which strips the trailing newline.
6. `infra-apply` also needs `HCLOUD_TOKEN`, `INFRA_SERVER_ID` and `TF_STATE_R2_*` secrets, plus the `INFRA_DEPLOY_SSH_PUBLIC_KEYS` variable (JSON array of key text).

`tofu destroy` removes only the firewall; delete the server in the console.

## When CI can't

- **Restore by hand** if the automatic restore didn't run: Hetzner console → Snapshots → newest `ci-pre-apply` → Rebuild.
- **Deploy or roll back:** Ruby 3+ and `bundle install`, export `KAMAL_SERVER_IP`, `KAMAL_REGISTRY_USERNAME` and every name in `.kamal/secrets`, then `bundle exec kamal deploy -c config/deploy.<service>.yml --skip-push --version=<sha>` or `kamal rollback`; for an app set `APP=<app>` and use `config/deploy.app.yml`. `kamal config` checks the environment without deploying.
- **Prometheus target missing:** it finds apps by their service names on each app's own network (`config/app-networks.json`), and Alerts' metrics on port 8003.
