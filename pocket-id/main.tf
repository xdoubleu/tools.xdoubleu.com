# From Cloudflare One's sign-in settings. Secret, because it names the
# Cloudflare team and the log of a run is public.
variable "cloudflare_callback_url" {
  type      = string
  sensitive = true

  validation {
    condition     = can(regex("^https://[a-z0-9-]+\\.cloudflareaccess\\.com/cdn-cgi/access/callback$", var.cloudflare_callback_url))
    error_message = "The GitHub secret CLOUDFLARE_ACCESS_CALLBACK_URL must look like https://<team>.cloudflareaccess.com/cdn-cgi/access/callback."
  }
}

# The groups and apps in Pocket ID. Who is in a group is decided in Pocket ID
# itself, never here.
locals {
  # The same list the API's gate reads, so the names can't differ.
  apps = jsondecode(file("${path.module}/../platform/api/access/apps.json"))

  groups = toset(concat(
    flatten([for app in local.apps : values(app)]),
    ["tools_admin", "open_webui_admins", "open_webui_users", "cloudflare_one"],
  ))

  # groups: who may sign in; null is everyone with an account.
  # Not here: `opentofu`, the client this signs in with.
  clients = {
    tools = {
      name     = "Tools (legacy)"
      url      = "https://tools.xdoubleu.com"
      callback = "/api/auth/pocket-id/callback"
      groups   = null
    }
    open-webui = {
      name     = "Open WebUI"
      url      = "https://ai.xdoubleu.com"
      callback = "/oauth/oidc/callback"
      groups   = ["open_webui_admins", "open_webui_users"]
    }
    # Not a page to open, so no URL. Cloudflare holds its client secret, which
    # is not needed here.
    cloudflare-one = {
      name     = "Cloudflare One"
      url      = null
      callback = null
      groups   = ["cloudflare_one"]
    }
  }

  # What is in Pocket ID now. A client made by hand can have another ID.
  existing_groups = { for g in data.pocketid_groups.existing.groups : g.name => g.id }
  existing_clients = {
    for key, client in local.clients : key => one([
      for c in data.pocketid_clients.existing.clients : c
      if c.id == key || c.name == client.name
    ])
  }

  unlisted = concat(
    [for name in keys(local.existing_groups) : "group ${name}" if !contains(local.groups, name)],
    [
      for c in data.pocketid_clients.existing.clients : "client ${c.name}"
      # Programs register themselves with a metadata document; those don't count.
      if c.client_type == "standard" && c.id != "opentofu" &&
      !contains([for e in local.existing_clients : try(e.id, "")], c.id)
    ],
  )

  # Groups that may sign in now and wouldn't after this.
  losing = flatten([
    for key, client in local.clients : [
      for name, id in local.existing_groups : "${name} to ${client.name}"
      if client.groups != null && !contains(coalesce(client.groups, []), name) &&
      contains(try(local.existing_clients[key].allowed_user_groups, []), id)
    ]
  ])
}

# Stops before anything changes when Pocket ID has something this file doesn't
# know, so a list that is behind can't take anyone's access away.
resource "terraform_data" "complete" {
  lifecycle {
    precondition {
      condition     = length(local.unlisted) == 0
      error_message = "In Pocket ID but not in main.tf or apps.json: ${join(", ", local.unlisted)}. List it, or delete it in Pocket ID."
    }
    precondition {
      condition     = length(local.losing) == 0
      error_message = "Would lose access: ${join(", ", local.losing)}. List it, or take it away in Pocket ID first."
    }
  }
}

data "pocketid_groups" "existing" {}
data "pocketid_clients" "existing" {}

# What exists already is adopted by name, so its members stay.
import {
  for_each = {
    for group in data.pocketid_groups.existing.groups : group.name => group.id
    if contains(local.groups, group.name)
  }
  to = pocketid_group.this[each.key]
  id = each.value
}

resource "pocketid_group" "this" {
  for_each = local.groups

  name          = each.key
  friendly_name = title(replace(each.key, "_", " "))

  lifecycle {
    destroy        = false # an app that leaves the list keeps its group and members
    ignore_changes = [friendly_name, custom_claims, notes]
  }
}

import {
  for_each = { for key, client in local.existing_clients : key => client.id if client != null }
  to       = pocketid_client.this[each.key]
  id       = each.value
}

resource "pocketid_client" "this" {
  for_each = local.clients

  client_id  = try(local.existing_clients[each.key].id, each.key)
  name       = each.value.name
  launch_url = each.value.url
  callback_urls = (
    each.value.callback == null
    ? [var.cloudflare_callback_url]
    : ["${each.value.url}${each.value.callback}"]
  )
  is_public = each.value.callback != null # PKCE instead of a secret
  # Off for an app with a secret: Cloudflare only sends it when told to.
  pkce_enabled = each.value.callback != null
  allowed_user_groups = (
    each.value.groups == null ? null
    : [for group in each.value.groups : pocketid_group.this[group].id]
  )

  lifecycle {
    destroy = false
    # Set by hand, if at all.
    ignore_changes = [logout_callback_urls, federated_identities]
  }
}
