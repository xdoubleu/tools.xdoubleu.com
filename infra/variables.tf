variable "hcloud_token" {
  description = "Hetzner Cloud API token (read+write). Export as TF_VAR_hcloud_token or pass with -var."
  type        = string
  sensitive   = true
}

variable "server_id" {
  description = "ID of the Hetzner server, created manually via the console, that the firewall attaches to and harden.sh runs against."
  type        = string
}

variable "server_ip" {
  description = "Public IPv4 of the manually-created server, used for the hardening provisioner's SSH connection."
  type        = string
}

variable "deploy_ssh_public_keys" {
  description = "SSH public keys to authorize on the new non-root deploy user — your own key plus a dedicated, unencrypted CI deploy key (webfactory/ssh-agent runs headless and can't unlock a passphrase-protected key, so CI needs its own). Each entry is either the key's literal text (ssh-.../ecdsa-...) or a path to a .pub file (~ allowed), which Tofu reads for you."
  type        = list(string)

  # tfvars isn't shell-interpolated, so a literal "$(cat ...)" would be
  # silently ignored by sshd; reject it. Paths are read in main.tf.
  validation {
    condition     = alltrue([for key in var.deploy_ssh_public_keys : can(regex("^(ssh-|ecdsa-)", key)) || can(file(pathexpand(key)))])
    error_message = "Each entry must be the public key's literal text (ssh-/ecdsa-) or a readable path to a .pub file — not a $(cat ...) shell substitution, since .tfvars files are not shell-interpolated."
  }
}

variable "release_check_resend_api_key" {
  description = "Resend API key used by the VPS-local release-upgrade-check systemd timer to email a notification when a new Ubuntu LTS is available. Reuses api/web's own RESEND_API_KEY environment secret (same Resend account, no reason for a second key) — host-level tooling, written to a file on the VPS by a Tofu provisioner rather than passed to the container. Supplied in the infra-apply CI job as TF_VAR_release_check_resend_api_key from that same RESEND_API_KEY secret — see infra/README.md."
  type        = string
  sensitive   = true
}

variable "release_check_email_from" {
  description = "From address for the release-upgrade-check timer's notification email."
  type        = string
}

variable "release_check_email_to" {
  description = "Recipient address for the release-upgrade-check timer's notification email."
  type        = string
}

variable "observability_ingest_secret" {
  description = "Shared secret the `api` container requires as a bearer token on GET /metrics (internal/platform/observability/metrics.go). null_resource.prometheus writes it to a file on the VPS that infra/prometheus.yml's `api` scrape job reads via credentials_file — host-level, not passed to any container by Tofu. Reuses the api's own OBSERVABILITY_INGEST_SECRET repo Secret (same value, one place to rotate); supplied in the infra-apply CI job as TF_VAR_observability_ingest_secret from that secret — see infra/README.md. Empty is allowed: the gate then fails open on the api side too."
  type        = string
  sensitive   = true
}

variable "factory_alert_webhook_secret" {
  description = "Bearer token Alertmanager sends to POST /factory/routine-trigger (internal/platform/factory/http/routine_trigger.go). null_resource.prometheus writes it to a file on the VPS that infra/alertmanager.yml reads via credentials_file. Reuses the api's FACTORY_ALERT_WEBHOOK_SECRET repo Secret (same value, one place to rotate); supplied in the infra-apply CI job as TF_VAR_factory_alert_webhook_secret."
  type        = string
  sensitive   = true
}

variable "slack_webhook_url" {
  description = "Slack incoming webhook that Alertmanager posts urgent alerts to, without our own server in between. The FACTORY_SLACK_WEBHOOK_URL repo Secret; supplied in the infra-apply CI job as TF_VAR_slack_webhook_url."
  type        = string
  sensitive   = true
}

# No app secrets: Tofu provisions the host; main.yml's deploy-kamal job
# deploys the app with repo Secrets.
