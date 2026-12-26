# Private pages, reachable only from enrolled devices with the VPN on.
locals {
  # A name is reachable only when it is listed here. The server's tunnel resolves
  # it as a network alias, so the container needs the same alias. Names ending in
  # .internal or .local don't work: devices resolve those themselves.
  private_hostnames = toset([
    "prometheus.vpn.xdoubleu.com",
  ])
}

data "cloudflare_zero_trust_organization" "this" {
  account_id = var.account_id
}

# Made by hand, so its key never enters the state; the key is the
# CLOUDFLARED_TUNNEL_TOKEN secret (config/deploy.cloudflared.yml).
data "cloudflare_zero_trust_tunnel_cloudflared" "server" {
  account_id = var.account_id
  filter = {
    name       = "server"
    is_deleted = false
  }
}

resource "cloudflare_zero_trust_network_hostname_route" "private" {
  for_each = local.private_hostnames

  account_id = var.account_id
  hostname   = each.value
  tunnel_id  = data.cloudflare_zero_trust_tunnel_cloudflared.server.tunnel_id
}

# Pocket ID admits only its group; the claim, set on that same group, refuses
# everyone else here too if the client is ever opened to all users.
resource "cloudflare_zero_trust_access_policy" "enroll" {
  account_id = var.account_id
  name       = "Pocket ID group cloudflare_one"
  decision   = "allow"
  include    = [{ login_method = { id = var.identity_provider_id } }]
  require = [{
    oidc = {
      identity_provider_id = var.identity_provider_id
      claim_name           = "cloudflare_one"
      claim_value          = "member"
    }
  }]
}

import {
  to = cloudflare_zero_trust_access_application.enrollment
  id = "accounts/${var.account_id}/${var.enrollment_app_id}"
}

resource "cloudflare_zero_trust_access_application" "enrollment" {
  account_id                = var.account_id
  type                      = "warp"
  name                      = "Device enrollment"
  allowed_idps              = [var.identity_provider_id]
  auto_redirect_to_identity = true
  policies                  = [{ id = cloudflare_zero_trust_access_policy.enroll.id, precedence = 1 }]
}

import {
  to = cloudflare_zero_trust_device_settings.this
  id = var.account_id
}

# UDP carries the DNS lookups of private names.
resource "cloudflare_zero_trust_device_settings" "this" {
  account_id                = var.account_id
  gateway_proxy_enabled     = true
  gateway_udp_proxy_enabled = true
}

import {
  to = cloudflare_zero_trust_device_default_profile.this
  id = var.account_id
}

# Only this goes through the VPN; everything else leaves the device as usual.
resource "cloudflare_zero_trust_device_default_profile" "this" {
  account_id = var.account_id
  include = [
    { address = "172.64.128.0/20", description = "Private names (IPv4)" },
    { address = "2606:4700:0cf1:4000::/64", description = "Private names (IPv6)" },
    { host = "id.xdoubleu.com", description = "Sign-in" },
    { host = data.cloudflare_zero_trust_organization.this.auth_domain, description = "Sign-in" },
  ]
}
