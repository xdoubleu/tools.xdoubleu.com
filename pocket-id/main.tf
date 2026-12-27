# The groups and apps in Pocket ID. Who is in a group is decided in Pocket ID
# itself, never here.
locals {
  # The same list the API's gate reads, so the names can't differ.
  apps = jsondecode(file("${path.module}/../platform/api/access/apps.json"))

  groups = toset(concat(
    flatten([for app in local.apps : values(app)]),
    ["tools_admin", "open_webui_admins"],
  ))

  # groups: who may sign in; null is everyone with an account.
  clients = {
    tools = {
      name     = "Tools"
      url      = "https://tools.xdoubleu.com"
      callback = "/api/auth/pocket-id/callback"
      groups   = null
    }
    open-webui = {
      name     = "Open WebUI"
      url      = "https://ai.xdoubleu.com"
      callback = "/oauth/oidc/callback"
      groups   = ["open_webui_admins"]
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
  for_each = {
    for client in data.pocketid_clients.existing.clients : client.id => client.id
    if contains(keys(local.clients), client.id)
  }
  to = pocketid_client.this[each.key]
  id = each.value
}

resource "pocketid_client" "this" {
  for_each = local.clients

  client_id     = each.key
  name          = each.value.name
  launch_url    = each.value.url
  callback_urls = ["${each.value.url}${each.value.callback}"]
  is_public     = true # PKCE instead of a secret
  allowed_user_groups = (
    each.value.groups == null ? null
    : [for group in each.value.groups : pocketid_group.this[group].id]
  )

  lifecycle {
    destroy = false
  }
}
