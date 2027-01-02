#!/usr/bin/env bash
# Host-side setup for the gateway / Pocket ID / pocket-id-proxy Compose stack.
# Run by infra/main.tf as deploy. Secrets and images are written by
# scripts/kamal/deploy_runtime.sh on deploy; this only installs the timer that keeps
# the stack up on boot and after a crash.
set -euo pipefail

install -d -m 700 /home/deploy/runtime

sudo tee /etc/systemd/system/runtime-compose.service >/dev/null <<'EOF'
[Unit]
Description=Ensure the gateway, Pocket ID and Pocket ID proxy stack is up
After=docker.service network-online.target
Requires=docker.service
Wants=network-online.target

[Service]
Type=oneshot
User=deploy
Group=docker
WorkingDirectory=/home/deploy/runtime
ExecStart=/usr/bin/flock /home/deploy/runtime/.compose.lock /usr/bin/docker compose up -d --remove-orphans
Restart=on-failure
RestartSec=10

[Install]
WantedBy=multi-user.target
EOF

sudo tee /etc/systemd/system/runtime-compose.timer >/dev/null <<'EOF'
[Unit]
Description=Re-ensure the gateway runtime stack every 2 minutes

[Timer]
OnBootSec=1min
OnUnitActiveSec=2min

[Install]
WantedBy=timers.target
EOF

sudo systemctl daemon-reload
sudo systemctl enable runtime-compose.service
sudo systemctl enable --now runtime-compose.timer
