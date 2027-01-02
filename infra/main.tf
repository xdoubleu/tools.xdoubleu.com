# Non-literal entries are .pub paths (tfvars can't interpolate `$(cat ...)`).
locals {
  deploy_ssh_public_keys = [
    for key in var.deploy_ssh_public_keys :
    can(regex("^(ssh-|ecdsa-)", key)) ? key : trimspace(file(pathexpand(key)))
  ]

  # Pulls first so a moved tag (postgres:17) is picked up. A failed pull keeps
  # the local images: failing the apply would rebuild the VPS from its snapshot.
  compose_up = "{ timeout 300 docker compose pull --quiet || echo 'docker compose pull failed; keeping the local images' >&2; } && docker compose up -d --remove-orphans"
}

# Attached by ID to the manually created server (infra/README.md).
resource "hcloud_firewall" "vps" {
  name = "tools-xdoubleu-com-vps"

  # No open ports: the web and SSH come in through Cloudflare's tunnel, which connects
  # outwards (infra/cloudflare/README.md). If it breaks, add a rule for 22, 80 or 443 in
  # Hetzner's console; the next apply takes it away again.
  # This rule lets nobody in: 192.0.2.1 is reserved for documentation. Without any rule,
  # the provider leaves the old ones in place.
  rule {
    direction  = "in"
    protocol   = "tcp"
    port       = "443"
    source_ips = ["192.0.2.1/32"]
  }
}

resource "hcloud_firewall_attachment" "vps" {
  firewall_id = hcloud_firewall.vps.id
  server_ids  = [var.server_id]
}

# Runs the idempotent harden.sh as `deploy` via sudo; re-runs when it changes.
# Never root: harden.sh sets PermitRootLogin no, so root SSH only works on a
# brand-new server's first run, which is a manual step (infra/README.md).
resource "null_resource" "harden" {
  triggers = {
    script_hash = filesha256("${path.module}/harden.sh")
  }

  connection {
    type  = "ssh"
    host  = var.server_ip
    user  = "deploy"
    agent = true # picks up SSH_AUTH_SOCK; file(private_key) can't handle a passphrase-protected key
  }

  provisioner "file" {
    source      = "${path.module}/harden.sh"
    destination = "/tmp/harden.sh"
  }

  provisioner "remote-exec" {
    inline = [
      "chmod +x /tmp/harden.sh",
      "sudo /tmp/harden.sh '${join("\n", local.deploy_ssh_public_keys)}'",
    ]
  }
}

# Authorizes key changes as `deploy`, never root, so it can re-run any time.
resource "null_resource" "deploy_keys" {
  depends_on = [null_resource.harden]

  triggers = {
    keys_hash = sha256(join("\n", local.deploy_ssh_public_keys))
  }

  connection {
    type  = "ssh"
    host  = var.server_ip
    user  = "deploy"
    agent = true
  }

  provisioner "remote-exec" {
    inline = [
      # POSIX sh only: remote-exec uses dash, which rejects `<<<`.
      <<-EOT
        AUTH_KEYS=/home/deploy/.ssh/authorized_keys
        echo '${join("\n", local.deploy_ssh_public_keys)}' | while IFS= read -r key; do
          [ -z "$key" ] && continue
          grep -qxF "$key" "$AUTH_KEYS" || echo "$key" >>"$AUTH_KEYS"
        done
      EOT
    ]
  }
}

# Kept in local Tofu state; read with `tofu output -raw postgres_password`.
resource "random_password" "postgres" {
  length  = 32
  special = false # avoid shell-quoting issues in .env / remote-exec
}

output "postgres_password" {
  value     = random_password.postgres.result
  sensitive = true
}

# Postgres needs this external network to start, and Kamal needs Postgres
# for its health check, so it's created here rather than by `kamal setup`.
resource "null_resource" "kamal_network" {
  depends_on = [null_resource.harden]

  connection {
    type  = "ssh"
    host  = var.server_ip
    user  = "deploy"
    agent = true
  }

  provisioner "remote-exec" {
    # `kamal setup` also creates it if missing, so order doesn't matter.
    inline = ["docker network create kamal || true"]
  }
}

# Monitoring's own, so the apps can't reach it.
resource "null_resource" "monitoring_network" {
  depends_on = [null_resource.harden]

  connection {
    type  = "ssh"
    host  = var.server_ip
    user  = "deploy"
    agent = true
  }

  provisioner "remote-exec" {
    inline = ["docker network inspect monitoring >/dev/null 2>&1 || docker network create monitoring"]
  }
}

# Open WebUI's own, shared only with Postgres and kamal-proxy.
resource "null_resource" "open_webui_network" {
  depends_on = [null_resource.harden]

  connection {
    type  = "ssh"
    host  = var.server_ip
    user  = "deploy"
    agent = true
  }

  provisioner "remote-exec" {
    inline = ["docker network inspect open-webui >/dev/null 2>&1 || docker network create open-webui"]
  }
}

locals {
  app_networks = jsondecode(file("${path.module}/config/app-networks.json"))
  app_network_names = concat(
    [for app in local.app_networks.apps : "app-${app}"],
    [for pair in local.app_networks.pairs : "pair-${pair[0]}-${pair[1]}"],
  )
  # One /24 each from a private range outside Docker's default pools.
  app_network_subnets = [
    for i, name in local.app_network_names :
    "${name} ${cidrsubnet("10.210.0.0/16", 8, i)}"
  ]
}

# Every app's own network and every allowed app-pair network. Pair networks
# hold only the two apps that may call each other.
resource "null_resource" "app_networks" {
  depends_on = [null_resource.harden]

  triggers = {
    networks_hash = sha256(join("\n", local.app_network_subnets))
  }

  connection {
    type  = "ssh"
    host  = var.server_ip
    user  = "deploy"
    agent = true
  }

  provisioner "remote-exec" {
    inline = [
      for entry in local.app_network_subnets :
      "set -- ${entry}; docker network inspect $1 >/dev/null 2>&1 || docker network create --subnet $2 $1"
    ]
  }
}

# Uploads the script/env for the timer harden.sh enables, kept here so edits
# don't change harden.sh's trigger hash.
resource "null_resource" "release_upgrade_check" {
  depends_on = [null_resource.harden]

  triggers = {
    script_hash = filesha256("${path.module}/release-upgrade-check.sh")
    env_hash = sha256(join("\n", [
      var.release_check_resend_api_key, var.release_check_email_from, var.release_check_email_to
    ]))
  }

  connection {
    type  = "ssh"
    host  = var.server_ip
    user  = "deploy"
    agent = true
  }

  provisioner "file" {
    source      = "${path.module}/release-upgrade-check.sh"
    destination = "/tmp/release-upgrade-check.sh"
  }

  provisioner "file" {
    content     = <<-EOT
      RESEND_API_KEY=${var.release_check_resend_api_key}
      NOTIFY_EMAIL_FROM=${var.release_check_email_from}
      NOTIFY_EMAIL_TO=${var.release_check_email_to}
    EOT
    destination = "/tmp/release-upgrade-check.env"
  }

  provisioner "remote-exec" {
    inline = [
      "sudo mv /tmp/release-upgrade-check.sh /usr/local/bin/release-upgrade-check.sh",
      "sudo chmod +x /usr/local/bin/release-upgrade-check.sh",
      "sudo mv /tmp/release-upgrade-check.env /etc/release-upgrade-check.env",
      "sudo chown root:root /etc/release-upgrade-check.env",
      "sudo chmod 600 /etc/release-upgrade-check.env",
      "sudo systemctl restart release-upgrade-check.timer",
    ]
  }
}

# Runs as `deploy` (in the docker group via harden.sh).
resource "null_resource" "postgres" {
  depends_on = [null_resource.harden, null_resource.kamal_network, null_resource.open_webui_network, null_resource.app_networks]

  triggers = {
    compose_hash  = filesha256("${path.module}/postgres-compose.yml")
    password_hash = sha256(random_password.postgres.result)
    # An inline remote-exec edit changes no other trigger, so it would never run.
    command_hash = sha256(local.compose_up)
  }

  connection {
    type  = "ssh"
    host  = var.server_ip
    user  = "deploy"
    agent = true
  }

  provisioner "remote-exec" {
    inline = ["mkdir -p /home/deploy/postgres"]
  }

  provisioner "file" {
    source      = "${path.module}/postgres-compose.yml"
    destination = "/home/deploy/postgres/docker-compose.yml"
  }

  provisioner "file" {
    content     = <<-EOT
      POSTGRES_PASSWORD=${random_password.postgres.result}
    EOT
    destination = "/home/deploy/postgres/.env"
  }

  provisioner "remote-exec" {
    inline = [
      "chmod 600 /home/deploy/postgres/.env",
      "cd /home/deploy/postgres && ${local.compose_up}",
    ]
  }
}

# Runtime stack files and the timer that keeps gateway, Pocket ID and its read
# proxy up across reboots. scripts/kamal/deploy_runtime.sh writes the secrets/images.
resource "null_resource" "runtime" {
  depends_on = [
    null_resource.harden,
    null_resource.kamal_network,
    null_resource.open_webui_network,
    null_resource.app_networks,
  ]

  triggers = {
    compose_hash     = filesha256("${path.module}/runtime/compose.yml")
    gateway_env_hash = filesha256("${path.module}/runtime/gateway.env")
    pocket_env_hash  = filesha256("${path.module}/runtime/pocket-id.env")
    proxy_env_hash   = filesha256("${path.module}/runtime/pocket-id-proxy.env")
    setup_hash       = filesha256("${path.module}/runtime-setup.sh")
  }

  connection {
    type  = "ssh"
    host  = var.server_ip
    user  = "deploy"
    agent = true
  }

  provisioner "remote-exec" {
    inline = ["mkdir -p /home/deploy/runtime"]
  }

  provisioner "file" {
    source      = "${path.module}/runtime/compose.yml"
    destination = "/home/deploy/runtime/compose.yml"
  }

  provisioner "file" {
    source      = "${path.module}/runtime/gateway.env"
    destination = "/home/deploy/runtime/gateway.env"
  }

  provisioner "file" {
    source      = "${path.module}/runtime/pocket-id.env"
    destination = "/home/deploy/runtime/pocket-id.env"
  }

  provisioner "file" {
    source      = "${path.module}/runtime/pocket-id-proxy.env"
    destination = "/home/deploy/runtime/pocket-id-proxy.env"
  }

  provisioner "file" {
    source      = "${path.module}/runtime-setup.sh"
    destination = "/tmp/runtime-setup.sh"
  }

  provisioner "remote-exec" {
    inline = [
      "chmod +x /tmp/runtime-setup.sh",
      "/tmp/runtime-setup.sh",
    ]
  }
}

# Host metrics exporter; no secrets, so no .env file.
resource "null_resource" "node_exporter" {
  depends_on = [null_resource.harden, null_resource.monitoring_network]

  triggers = {
    compose_hash = filesha256("${path.module}/node-exporter-compose.yml")
    command_hash = sha256(local.compose_up)
  }

  connection {
    type  = "ssh"
    host  = var.server_ip
    user  = "deploy"
    agent = true
  }

  provisioner "remote-exec" {
    inline = ["mkdir -p /home/deploy/node-exporter"]
  }

  provisioner "file" {
    source      = "${path.module}/node-exporter-compose.yml"
    destination = "/home/deploy/node-exporter/docker-compose.yml"
  }

  provisioner "remote-exec" {
    inline = [
      "cd /home/deploy/node-exporter && ${local.compose_up}",
    ]
  }
}

locals {
  # The origin probe target needs the VPS address.
  prometheus_config = replace(file("${path.module}/prometheus.yml"), "__SERVER_IP__", var.server_ip)
  # Alertmanager's Alerts bridge webhook needs the person's Pocket ID ingest key.
  alertmanager_config = replace(
    file("${path.module}/alertmanager.yml"), "__ALERTS_WEBHOOK_URL__", var.alerts_webhook_url
  )
}

# Prometheus + postgres_exporter; reuses random_password.postgres for
# postgres_exporter's DATA_SOURCE_NAME.
resource "null_resource" "prometheus" {
  depends_on = [null_resource.harden, null_resource.kamal_network, null_resource.monitoring_network, null_resource.postgres, null_resource.app_networks]

  triggers = {
    compose_hash  = filesha256("${path.module}/prometheus-compose.yml")
    config_hash   = sha256(local.prometheus_config)
    blackbox_hash = filesha256("${path.module}/blackbox.yml")
    alerts_hash   = filesha256("${path.module}/prometheus-rules/alerts.yml")
    # Alertmanager config, including the Alerts bridge ingest URL.
    alertmanager_hash = sha256(local.alertmanager_config)
    # Hash, not the password itself.
    password_hash = sha256(random_password.postgres.result)
    # Restarts Prometheus when the /metrics bearer token rotates.
    ingest_secret_hash = sha256(var.observability_ingest_secret)
    # Setup commands live in a file so edits change a trigger; an inline
    # remote-exec edit changes no trigger and never runs.
    setup_hash = filesha256("${path.module}/prometheus-setup.sh")
  }

  connection {
    type  = "ssh"
    host  = var.server_ip
    user  = "deploy"
    agent = true
  }

  provisioner "remote-exec" {
    inline = ["mkdir -p /home/deploy/prometheus"]
  }

  provisioner "file" {
    source      = "${path.module}/prometheus-compose.yml"
    destination = "/home/deploy/prometheus/docker-compose.yml"
  }

  provisioner "file" {
    content     = local.prometheus_config
    destination = "/home/deploy/prometheus/prometheus.yml"
  }

  provisioner "file" {
    source      = "${path.module}/blackbox.yml"
    destination = "/home/deploy/prometheus/blackbox.yml"
  }

  provisioner "file" {
    source      = "${path.module}/prometheus-rules/alerts.yml"
    destination = "/home/deploy/prometheus/alerts.yml"
  }

  provisioner "file" {
    content     = local.alertmanager_config
    destination = "/home/deploy/prometheus/alertmanager.yml"
  }

  provisioner "file" {
    content     = <<-EOT
      DATA_SOURCE_NAME=postgresql://postgres:${random_password.postgres.result}@postgres:5432/postgres?sslmode=disable
    EOT
    destination = "/home/deploy/prometheus/.env"
  }

  # Bearer token for the `alerts` scrape job; mounted read-only.
  provisioner "file" {
    content     = var.observability_ingest_secret
    destination = "/home/deploy/prometheus/ingest_secret"
  }

  provisioner "file" {
    source      = "${path.module}/prometheus-setup.sh"
    destination = "/home/deploy/prometheus/prometheus-setup.sh"
  }

  # See setup_hash in `triggers`.
  provisioner "remote-exec" {
    inline = ["cd /home/deploy/prometheus && bash prometheus-setup.sh"]
  }
}
