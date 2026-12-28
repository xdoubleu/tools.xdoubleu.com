# The VPN: what an enrolled device reaches on the server, and who may enroll one.
locals {
  pocket_id     = one([for p in data.cloudflare_zero_trust_access_identity_providers.all.result : p.id if p.name == "Pocket ID"])
  enrollment_id = one([for a in data.cloudflare_zero_trust_access_applications.all.result : a.id if a.type == "warp"])
  # GitHub's key. Empty until it is made, and then nothing below lets one in.
  deploy_tokens = toset([for t in data.cloudflare_zero_trust_access_service_tokens.all.result : t.id if t.name == "GitHub deploys"])
}

# Pocket ID was added as identity provider by hand, so its client secret stays
# out of the state.
data "cloudflare_zero_trust_access_identity_providers" "all" {
  account_id = var.account_id
}

data "cloudflare_zero_trust_access_applications" "all" {
  account_id = var.account_id
}

# Made by hand, so its key never enters the state; GitHub has it as the
# CLOUDFLARE_DEPLOY_CLIENT_ID and CLOUDFLARE_DEPLOY_CLIENT_SECRET secrets.
data "cloudflare_zero_trust_access_service_tokens" "all" {
  account_id = var.account_id
}

data "cloudflare_zero_trust_organization" "this" {
  account_id = var.account_id
}

# Made by hand, so its key never enters the state; the key is the
# CLOUDFLARED_TUNNEL_TOKEN secret (tunnel-setup.sh).
data "cloudflare_zero_trust_tunnel_cloudflared" "server" {
  account_id = var.account_id
  filter = {
    name       = "server"
    is_deleted = false
  }
}

# The server's own address, so SSH and deploys use the same one with the VPN on.
resource "cloudflare_zero_trust_tunnel_cloudflared_route" "server" {
  account_id = var.account_id
  network    = "${var.server_ip}/32"
  tunnel_id  = data.cloudflare_zero_trust_tunnel_cloudflared.server.tunnel_id
  comment    = "SSH to the server"
}

# Who joins with Pocket ID needs its group server_ssh too, a claim here. The two
# others who can join have no Pocket ID claims: a deploy, which is no person, and
# a member of this Cloudflare account, who can change these rules anyway.
resource "cloudflare_zero_trust_gateway_policy" "ssh_group_only" {
  account_id = var.account_id
  name       = "SSH only for Pocket ID group server_ssh"
  action     = "block"
  enabled    = true
  filters    = ["l4"]
  precedence = 900
  traffic    = "net.dst.ip == ${var.server_ip} and net.dst.port == 22"
  identity   = "any(identity.oidc_claims[*] == \"cloudflare_one=member\") and not(any(identity.oidc_claims[*] == \"server_ssh=member\"))"
}

# Of the server only SSH, which still asks for a key of its own. A program's
# device has no user, so a page that isn't for everyone here needs a rule that
# asks for one.
resource "cloudflare_zero_trust_gateway_policy" "ssh" {
  account_id = var.account_id
  name       = "SSH to the server"
  action     = "allow"
  enabled    = true
  filters    = ["l4"]
  precedence = 1000
  traffic    = "net.dst.ip == ${var.server_ip} and net.dst.port == 22"
}

resource "cloudflare_zero_trust_gateway_policy" "nothing_else" {
  account_id = var.account_id
  name       = "Nothing else on the server"
  action     = "block"
  enabled    = true
  filters    = ["l4"]
  precedence = 2000
  traffic    = "net.dst.ip == ${var.server_ip}"
}

# Pocket ID admits only its group; the claim, set on that same group, refuses
# everyone else here too if the client is ever opened to all users.
resource "cloudflare_zero_trust_access_policy" "enroll" {
  account_id = var.account_id
  name       = "Pocket ID group cloudflare_one"
  decision   = "allow"
  include    = [{ login_method = { id = local.pocket_id } }]
  require = [{
    oidc = {
      identity_provider_id = local.pocket_id
      claim_name           = "cloudflare_one"
      claim_value          = "member"
    }
  }]
}

# The way in when Pocket ID is down. New accounts get this provider from
# Cloudflare itself; then that one is used.
import {
  for_each = toset([for p in data.cloudflare_zero_trust_access_identity_providers.all.result : p.id if p.type == "cloudflare"])
  to       = cloudflare_zero_trust_access_identity_provider.cloudflare
  id       = "accounts/${var.account_id}/${each.key}"
}

resource "cloudflare_zero_trust_access_identity_provider" "cloudflare" {
  account_id = var.account_id
  name       = "Cloudflare"
  type       = "cloudflare"
  config     = { restrict_to_account_members = true }
}

resource "cloudflare_zero_trust_access_policy" "account_member" {
  account_id = var.account_id
  name       = "Members of this Cloudflare account"
  decision   = "allow"
  include    = [{ login_method = { id = cloudflare_zero_trust_access_identity_provider.cloudflare.id } }]
}

# A deploy joins with that one key, without a person.
resource "cloudflare_zero_trust_access_policy" "deploy" {
  for_each   = local.deploy_tokens
  account_id = var.account_id
  name       = "GitHub deploys"
  decision   = "non_identity"
  include    = [{ service_token = { token_id = each.key } }]
}

import {
  to = cloudflare_zero_trust_access_application.enrollment
  id = nonsensitive("accounts/${var.account_id}/${local.enrollment_id}")
}

resource "cloudflare_zero_trust_access_application" "enrollment" {
  account_id   = var.account_id
  type         = "warp"
  name         = "Device enrollment"
  allowed_idps = [local.pocket_id, cloudflare_zero_trust_access_identity_provider.cloudflare.id]
  # Two ways to sign in, so Cloudflare asks which one.
  auto_redirect_to_identity = false
  policies = concat(
    [
      { id = cloudflare_zero_trust_access_policy.enroll.id, precedence = 1 },
      { id = cloudflare_zero_trust_access_policy.account_member.id, precedence = 3 },
    ],
    [for p in values(cloudflare_zero_trust_access_policy.deploy) : { id = p.id, precedence = 2 }],
  )
}

import {
  to = cloudflare_zero_trust_device_settings.this
  id = nonsensitive(var.account_id)
}

# UDP carries the DNS lookups of private names.
resource "cloudflare_zero_trust_device_settings" "this" {
  account_id                = var.account_id
  gateway_proxy_enabled     = true
  gateway_udp_proxy_enabled = true
}

import {
  to = cloudflare_zero_trust_device_default_profile.this
  id = nonsensitive(var.account_id)
}

# Only this goes through the VPN; everything else leaves the device as usual.
resource "cloudflare_zero_trust_device_default_profile" "this" {
  account_id = var.account_id
  include = [
    { address = "${var.server_ip}/32", description = "The server" },
    { address = "172.64.128.0/20", description = "Private names (IPv4)" },
    { address = "2606:4700:0cf1:4000::/64", description = "Private names (IPv6)" },
    { host = "id.xdoubleu.com", description = "Sign-in" },
    { host = data.cloudflare_zero_trust_organization.this.auth_domain, description = "Sign-in" },
  ]
}

# A deploy reaches the server and nothing else, and keeps the runner's own DNS:
# image builds and GitHub go on as without the VPN.
resource "cloudflare_zero_trust_device_custom_profile" "deploy" {
  for_each        = local.deploy_tokens
  account_id      = var.account_id
  name            = "GitHub deploys"
  match           = "identity.service_token_uuid == \"${each.key}\""
  precedence      = 100
  service_mode_v2 = { mode = "warp_tunnel_only" }
  include         = [{ address = "${var.server_ip}/32", description = "The server" }]
}
