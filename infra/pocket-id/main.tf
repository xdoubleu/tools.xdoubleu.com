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

# What the gateway signs in to Pocket ID with, per app. The gateway gets the same,
# from scripts/app_keys.sh.
variable "client_secrets" {
  type      = map(string)
  sensitive = true
  ephemeral = true # never in the state

  validation {
    condition     = alltrue([for secret in values(var.client_secrets) : can(regex("^[A-Za-z0-9]{32,}$", secret))])
    error_message = "A client secret is missing or not 32+ letters and digits: see scripts/app_keys.sh and the GitHub secret APPS_KEY."
  }
}

# The groups and apps in Pocket ID. Who is in a group is decided in Pocket ID
# itself, never here.
locals {
  # The same list the API's gate reads, so the names can't differ.
  apps = jsondecode(file("${path.module}/../../platform/api/access/apps.json"))

  # Who may open each app: its users and admins, and those of the apps that need it,
  # such as Food for Family. The gateway asks for the same groups.
  opens = {
    for name in keys(local.apps) : name => distinct(flatten([
      for other, app in local.apps : [for key in ["users", "admins"] : app[key] if can(app[key])]
      if other == name || contains(try(app.needs, []), name)
    ]))
  }

  # The version of each app's keys (scripts/app_keys.sh).
  key_versions = jsondecode(file("${path.module}/../../config/app-keys.json"))

  # What a program may do per app; the gateway and the API read the same list.
  mcp = jsondecode(file("${path.module}/../../platform/api/access/mcp.json"))

  groups = toset(concat(
    # Not what an app needs of another: that gives no group.
    flatten([for app in local.apps : [for key in ["users", "admins"] : app[key] if can(app[key])]]),
    ["tools_admin", "open_webui_admins", "open_webui_users", "cloudflare_one"],
  ))

  # groups: who may sign in; null is everyone with an account.
  # secret: signs in with a client secret, as the gateway does; else with PKCE only.
  # Not here: clients made by hand with access to Pocket ID's own API
  # (`opentofu`, `connections-api`, `gateway-api`); only an admin can change them.
  clients = {
    tools = {
      name     = "Tools (legacy)"
      url      = "https://tools.xdoubleu.com"
      callback = "https://tools.xdoubleu.com/api/auth/pocket-id/callback"
      secret   = false
      groups   = null
    }
    open-webui = {
      name     = "Open WebUI"
      url      = "https://ai.xdoubleu.com"
      callback = "https://ai.xdoubleu.com/oauth/oidc/callback"
      secret   = false
      groups   = ["open_webui_admins", "open_webui_users"]
    }
    polls = {
      name     = "Polls"
      url      = "https://polls.xdoubleu.com"
      callback = "https://polls.xdoubleu.com/oauth/callback"
      secret   = true
      groups   = local.opens.polls
    }
    trains = {
      name     = "Trains"
      url      = "https://trains.xdoubleu.com"
      callback = "https://trains.xdoubleu.com/oauth/callback"
      secret   = true
      groups   = local.opens.trains
    }
    todos = {
      name     = "Todos"
      url      = "https://todos.xdoubleu.com"
      callback = "https://todos.xdoubleu.com/oauth/callback"
      secret   = true
      groups   = local.opens.todos
    }
    family = {
      name     = "Family"
      url      = "https://family.xdoubleu.com"
      callback = "https://family.xdoubleu.com/oauth/callback"
      secret   = true
      groups   = local.opens.family
    }
    connections = {
      name     = "Connections"
      url      = "https://connections.xdoubleu.com"
      callback = "https://connections.xdoubleu.com/oauth/callback"
      secret   = true
      groups   = local.opens.connections
    }
    games = {
      name     = "Games"
      url      = "https://games.xdoubleu.com"
      callback = "https://games.xdoubleu.com/oauth/callback"
      secret   = true
      groups   = local.opens.games
    }
    movies = {
      name     = "Movies & Series"
      url      = "https://movies.xdoubleu.com"
      callback = "https://movies.xdoubleu.com/oauth/callback"
      secret   = true
      groups   = local.opens.movies
    }
    food = {
      name     = "Food"
      url      = "https://food.xdoubleu.com"
      callback = "https://food.xdoubleu.com/oauth/callback"
      secret   = true
      groups   = local.opens.food
    }
    feeds = {
      name     = "Feeds"
      url      = "https://feeds.xdoubleu.com"
      callback = "https://feeds.xdoubleu.com/oauth/callback"
      secret   = true
      groups   = local.opens.feeds
    }
    books = {
      name     = "Books"
      url      = "https://books.xdoubleu.com"
      callback = "https://books.xdoubleu.com/oauth/callback"
      secret   = true
      groups   = local.opens.books
    }
    alerts = {
      name     = "Alerts"
      url      = "https://alerts.xdoubleu.com"
      callback = "https://alerts.xdoubleu.com/oauth/callback"
      secret   = true
      groups   = local.opens.alerts
    }
    learningpaths = {
      name     = "Learning paths"
      url      = "https://learningpaths.xdoubleu.com"
      callback = "https://learningpaths.xdoubleu.com/oauth/callback"
      secret   = true
      groups   = local.opens.learningpaths
    }
    taste = {
      name     = "Taste"
      url      = "https://taste.xdoubleu.com"
      callback = "https://taste.xdoubleu.com/oauth/callback"
      secret   = true
      groups   = local.opens.taste
    }
    # Not a page in My apps: people get a calendar key from Food itself.
    calendar = {
      name                          = "Food calendar"
      url                           = null
      callback                      = "https://food.xdoubleu.com/calendar/callback"
      secret                        = false
      groups                        = local.opens.food
      access_token_duration_minutes = 525600
    }
    # Not a page in My apps: people get a Kobo key from Books itself.
    kobo = {
      name                          = "Kobo"
      url                           = null
      callback                      = "https://books.xdoubleu.com/kobo/callback"
      secret                        = false
      groups                        = local.opens.books
      access_token_duration_minutes = 525600
    }
    # Not a page in My apps: people get a Todos hook key from Todos itself.
    todos-hooks = {
      name                          = "Todos hooks"
      url                           = null
      callback                      = "https://todos.xdoubleu.com/hooks/callback"
      secret                        = false
      groups                        = local.opens.todos
      access_token_duration_minutes = 525600
    }
    # Not a page in My apps: people get an ingest key from Alerts itself.
    alerts-ingest = {
      name                          = "Alerts ingest"
      url                           = null
      callback                      = "https://alerts.xdoubleu.com/settings/ingest/callback"
      secret                        = false
      groups                        = local.opens.alerts
      access_token_duration_minutes = 525600
    }
    # Not a page to open, so no URL. Cloudflare holds its client secret, which
    # is not needed here.
    cloudflare-one = {
      name     = "Cloudflare One"
      url      = null
      callback = null
      secret   = true
      groups   = ["cloudflare_one"]
    }
  }

  # An app of our own serves its icon itself. Pocket ID downloads it again when the
  # address changes, so the address names the content.
  own_icons = {
    for app in setsubtract(setintersection(keys(local.clients), keys(local.apps)), ["tools"]) :
    app => "${local.clients[app].url}/icon.svg?v=${filemd5("${path.module}/../../apps/${app}/web/icon.svg")}"
  }

  # From Pocket ID's own icon library, at a fixed version.
  library = "https://cdn.jsdelivr.net/gh/selfhst/icons@806af680effd2115b0a45d2947c393a706b83116/svg"
  other_icons = {
    tools          = "https://tools.xdoubleu.com/icon.svg"
    open-webui     = "${local.library}/open-webui.svg"
    cloudflare-one = "${local.library}/cloudflare-zero-trust.svg"
    calendar       = "${local.clients.food.url}/icon.svg?v=${filemd5("${path.module}/../../apps/food/web/icon.svg")}"
    kobo           = "${local.clients.books.url}/icon.svg?v=${filemd5("${path.module}/../../apps/books/web/icon.svg")}"
    todos-hooks    = "${local.clients.todos.url}/icon.svg?v=${filemd5("${path.module}/../../apps/todos/web/icon.svg")}"
    alerts-ingest  = "${local.clients.alerts.url}/icon.svg?v=${filemd5("${path.module}/../../apps/alerts/web/icon.svg")}"
  }

  # Every client has one: `tofu validate` fails on a client without.
  icons = {
    for key in keys(local.clients) : key => merge(local.own_icons, local.other_icons)[key]
  }

  # What is in Pocket ID now. A client made by hand can have another ID.
  existing_groups = { for g in data.pocketid_groups.existing.groups : g.name => g.id }
  existing_clients = {
    for key, client in local.clients : key => one([
      for c in data.pocketid_clients.existing.clients : c
      # A program that registered itself can have the same name, such as Open WebUI's connector.
      if c.id == key || (c.client_type == "standard" && c.name == client.name)
    ])
  }

  unlisted = concat(
    [for name in keys(local.existing_groups) : "group ${name}" if !contains(local.groups, name)],
    [
      for c in data.pocketid_clients.existing.clients : "client ${c.name}"
      # Programs register themselves with a metadata document; those don't count.
      if c.client_type == "standard" && !contains(["opentofu", "connections-api", "gateway-api"], c.id) &&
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

  # What someone set on a client in Pocket ID that is lost when Pocket ID is.
  by_hand = flatten([
    for key, client in local.existing_clients : [
      for what, there in {
        "a dark logo"       = client.has_dark_logo
        "logout addresses"  = length(coalesce(client.logout_callback_urls, [])) > 0
        "federated sign-in" = length(coalesce(client.federated_identities, [])) > 0
        "no consent screen" = client.skip_consent
        "notes"             = try(length(client.notes), 0) > 0
      } : "${what} of ${local.clients[key].name}" if there
    ] if client != null
  ])
}

# Only a warning in the log: nothing here overwrites these.
check "nothing_by_hand" {
  assert {
    condition     = length(local.by_hand) == 0
    error_message = "Set by hand in Pocket ID and not in main.tf: ${join(", ", local.by_hand)}."
  }
}

# Pocket ID lets only an admin change a client that has rights in Pocket ID.
check "opentofu_icon" {
  assert {
    condition = anytrue([
      for c in data.pocketid_clients.existing.clients : c.has_logo if c.id == "opentofu"
    ])
    error_message = "The client OpenTofu has no icon. Set it by hand in Pocket ID."
  }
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
    # A group that leaves the list is only forgotten here. Delete it in Pocket ID right
    # before merging that: the check below stops on one that is still there.
    destroy        = false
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
  logo_url   = local.icons[each.key]
  callback_urls = (
    each.value.callback == null
    ? [var.cloudflare_callback_url]
    : [each.value.callback]
  )
  is_public = !each.value.secret
  # The version goes up to replace the secret.
  client_secret_wo              = lookup(var.client_secrets, each.key, null)
  client_secret_wo_version      = contains(keys(local.apps), each.key) && each.value.secret ? local.key_versions[each.key] : null
  access_token_duration_minutes = try(each.value.access_token_duration_minutes, null)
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

# mcp.xdoubleu.com, for programs that act for a person. They choose on Pocket ID's
# consent screen what a program gets, per app.
resource "pocketid_api" "mcp" {
  name     = "My apps"
  resource = "https://mcp.xdoubleu.com"
  # Only those in CIMD_URL_ALLOWLIST (config/deploy.pocket-id.yml).
  allow_cimd_clients = true

  permissions = merge([
    for app, rights in local.mcp : {
      for right in rights : "${app}:${right}" => {
        name                     = "${title(app)}: ${right == "read" ? "read" : "change"}"
        allowed_for_cimd_clients = true
      }
    }
  ]...)
}
