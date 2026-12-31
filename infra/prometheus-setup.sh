#!/usr/bin/env bash
# Host-side setup for null_resource.prometheus (main.tf), run from
# /home/deploy/prometheus. Hashed into its triggers; keep it out of remote-exec.
set -euo pipefail

# Serializes with prometheus-compose.service's timer runs (below): two
# concurrent `compose up`s can race on a container recreate.
exec 9>.compose.lock
flock 9

# Left over from when Alertmanager posted critical alerts to Slack directly.
rm -f alertmanager_slack

# Same pull as main.tf's local.compose_up: a failed pull keeps the local images.
# The timer below never pulls.
timeout 300 docker compose pull --quiet || echo 'docker compose pull failed; keeping the local images' >&2
docker compose up -d --remove-orphans

# `up -d` doesn't recreate when a config file's content changes, so always
# SIGHUP to reload them. Non-fatal: a container that isn't running has
# nothing to reload, and failing here would make infra-apply rebuild the VPS
# from its snapshot.
for service in prometheus alertmanager blackbox-exporter; do
	docker compose kill -s HUP "$service" || echo "$service not running; skipped config reload" >&2
done

flock -u 9

# The timer re-runs `docker compose up -d` every 2 minutes (and on boot), which
# starts an exited or removed container whatever stopped it: a reboot, a kill, or a failed recreate.
# Installed here (not harden.sh) to stay coupled to this compose project.
sudo tee /etc/systemd/system/prometheus-compose.service >/dev/null <<'EOF'
[Unit]
Description=Ensure the Prometheus compose stack (tools.xdoubleu.com metrics) is up
After=docker.service network-online.target
Requires=docker.service
Wants=network-online.target

[Service]
Type=oneshot
User=deploy
Group=docker
WorkingDirectory=/home/deploy/prometheus
ExecStart=/usr/bin/flock /home/deploy/prometheus/.compose.lock /usr/bin/docker compose up -d --remove-orphans
Restart=on-failure
RestartSec=10

[Install]
WantedBy=multi-user.target
EOF
sudo tee /etc/systemd/system/prometheus-compose.timer >/dev/null <<'EOF'
[Unit]
Description=Re-ensure the Prometheus compose stack every 2 minutes

[Timer]
OnBootSec=1min
OnUnitActiveSec=2min

[Install]
WantedBy=timers.target
EOF
sudo systemctl daemon-reload
sudo systemctl enable prometheus-compose.service
# Restart, not start: `start` is a no-op on a unit that is still active.
sudo systemctl restart prometheus-compose.service
sudo systemctl enable --now prometheus-compose.timer
