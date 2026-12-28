# infra

OpenTofu for the Hetzner VPS: firewall, OS hardening (`harden.sh`), Postgres and the monitoring accessories. The server itself is created by hand.

## Decisions

- **Tofu provisions the host; Kamal deploys the app.** `deploy-kamal` in `main.yml` deploys every push to `main`. App secrets live only in the `production` Environment, never as tfvars.
- **SSH only answers over the VPN** (`cloudflare/`), for deploys too. People sign in to it with their Cloudflare account, not with Pocket ID. Hetzner's console is the way in when the VPN is down. Deploys join with a Cloudflare service token (`CLOUDFLARE_DEPLOY_CLIENT_ID`, `CLOUDFLARE_DEPLOY_CLIENT_SECRET`) that lasts a year; without it a deploy stops and names the key.
- **Apply runs in CI with no approval and no PR-time plan.** A plan needs the production credentials, which a PR can't reach. Instead `infra-apply` snapshots the VPS, applies, rebuilds from the snapshot on failure (lossy, accepted: a broken `harden.sh` has no clean undo) and keeps the newest 5 snapshots.
- **State lives in its own R2 bucket** with a token scoped to it, separate from the app's bucket, so one leaked credential doesn't imply the other.
- **The server updates itself.** Ubuntu's security updates, Docker and cloudflared install at 03:30 UTC; when one needs a reboot, it follows at 04:30. That is some minutes without apps. If the server stays away, Cloudflare mails (Tunnel Health Alert); if only an app does, Prometheus says so in Slack. A new Ubuntu LTS only sends an email (weekly `release-upgrade-check` timer); release upgrades are too risky unattended on a single box.
- **Postgres is plain `postgres:17`**, loopback only, reached over an SSH tunnel. It is Tofu-managed, not a Kamal accessory.
- **Accessories recover themselves.** `prometheus-compose.timer` re-runs `docker compose up -d` every 2 minutes, because `restart: unless-stopped` never restarts a container someone stopped or killed.
- **No log pipeline.** TLS handshake errors aren't alerted; the blackbox probe of the origin covers a broken handshake.
- **Deploy secrets are Environment secrets, never Variables.** The repo is public and only secrets are masked. Names are listed in `.kamal/secrets`, `main.yml` and the deploy config; `make lint/kamal-secrets` checks they agree. GitHub rejects `GITHUB_*` names, hence `KAMAL_GITHUB_*`.
- **The pentest account's credentials live in the runner's keychain** (`factory-runner config secret pentest-email|pentest-password|pentest-totp`), never in the repo.

## Rebuilding the box

1. Hetzner Console: create the server (fsn1, Ubuntu LTS, CX23) with your SSH key. Root is used only by the first `harden.sh` run, which creates `deploy` and disables root SSH; if that run fails, run `harden.sh` by hand as root.
2. State: an R2 bucket matching `versions.tf`, a token scoped to it, `cp backend.hcl.example backend.hcl`. Every local `tofu` command needs `AWS_ACCESS_KEY_ID`/`AWS_SECRET_ACCESS_KEY` set to that token.
3. `cp terraform.tfvars.example terraform.tfvars`, fill it in (`deploy_ssh_public_keys` entries are paths or literal key text, never `$(cat …)`), `ssh-add` your key, then `tofu init -backend-config=backend.hcl && tofu apply`.
4. `bundle exec kamal setup -c config/deploy.api.yml` once, to install kamal-proxy.
5. CI deploy key: an unencrypted ed25519 key whose public half goes in `deploy_ssh_public_keys`. Set the private half with `gh secret set KAMAL_SSH_KEY --env production < key`, not the web UI, which strips the trailing newline.
6. `infra-apply` also needs `HCLOUD_TOKEN`, `INFRA_SERVER_ID` and `TF_STATE_R2_*` secrets, plus the `INFRA_DEPLOY_SSH_PUBLIC_KEYS` variable (JSON array of key text).

`tofu destroy` removes only the firewall; delete the server in the console.

## When CI can't

- **Restore by hand** if the automatic restore didn't run: Hetzner console → Snapshots → newest `ci-pre-apply` → Rebuild.
- **Deploy or roll back:** Ruby 3+ and `bundle install`, export `KAMAL_SERVER_IP`, `KAMAL_REGISTRY_USERNAME` and every name in `.kamal/secrets`, then `bundle exec kamal deploy -c config/deploy.api.yml --skip-push --version=<sha>` or `kamal rollback`. `kamal config` checks the environment without deploying.
- **Prometheus target missing:** Docker service discovery needs the container's `service` label, the `kamal` network and socket access via `DOCKER_GID`; `docker logs prometheus | grep docker_sd` shows the error.

## Add a repo to the factory

Install the factory GitHub App on it, **Add repo** on the board (red-PR scope, one Sentry project slug already picked in the Sentry connection), check `/factory/monitoring` shows its signals, then enable routines.
