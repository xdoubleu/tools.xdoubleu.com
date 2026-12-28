#!/usr/bin/env bash
# Idempotent: runs Cloudflare's tunnel on the server. It connects outwards, so it
# needs no open port. A service of the host, not a container: a deploy that
# replaced it would cut the SSH connection it runs over. main.yml writes its token.
set -euo pipefail
export DEBIAN_FRONTEND=noninteractive NEEDRESTART_MODE=a

curl -fsSL --retry 3 https://pkg.cloudflare.com/cloudflare-main.gpg -o /usr/share/keyrings/cloudflare-main.gpg
echo "deb [signed-by=/usr/share/keyrings/cloudflare-main.gpg] https://pkg.cloudflare.com/cloudflared any main" \
	>/etc/apt/sources.list.d/cloudflared.list
apt-get update -y
apt-get install -y cloudflared
# Updated along with the host's security updates.
echo 'Unattended-Upgrade::Origins-Pattern:: "site=pkg.cloudflare.com";' >/etc/apt/apt.conf.d/51cloudflared

cat >/etc/systemd/system/cloudflared.service <<'EOF'
[Unit]
Description=Cloudflare tunnel
After=network-online.target
Wants=network-online.target

[Service]
Type=notify
EnvironmentFile=/etc/cloudflared.env
ExecStart=/usr/bin/cloudflared --no-autoupdate tunnel run
DynamicUser=yes
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
EOF
# Prometheus no longer reads its figures: Cloudflare says when the tunnel is down.
ufw delete allow from 172.16.0.0/12 to any port 20241 proto tcp || true
systemctl daemon-reload
systemctl enable cloudflared
# type=notify: returns once the tunnel is connected, and fails if it can't.
systemctl restart cloudflared
