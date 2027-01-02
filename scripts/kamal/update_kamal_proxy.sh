#!/usr/bin/env bash
# Reboots kamal-proxy when it is older than the installed Kamal gem requires;
# `kamal deploy` refuses to run until then. A reboot is a brief outage, so a
# recent enough proxy is left alone. The image is pulled first: a failed pull
# leaves the old proxy serving.

# usage: update_kamal_proxy.sh CONFIG
# env: KAMAL_SERVER_IP KAMAL_REGISTRY_USERNAME KAMAL_REGISTRY_PASSWORD
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"

log() { echo "$*" >&2; }

on_host() { ssh "deploy@${KAMAL_SERVER_IP:?}" "$@"; }

main() {
  [[ $# -eq 1 ]] || { log "usage: $0 CONFIG"; exit 2; }
  local config=$1 version_re='^v[0-9]+\.[0-9]+\.[0-9]+$' required image running
  required=$(bundle exec ruby -e 'require "kamal"; puts Kamal::Configuration::Proxy::Run::MINIMUM_VERSION')
  if [[ ! $required =~ $version_re ]]; then
    log "::error::Unexpected minimum kamal-proxy version from Kamal: '$required'"
    exit 1
  fi

  # `|| true` runs on the host: no container is fine, an ssh failure is not.
  image=$(on_host "docker inspect kamal-proxy --format '{{.Config.Image}}' 2>/dev/null || true")
  running=${image##*:}
  if [[ ! $running =~ $version_re ]]; then
    log "::notice::No versioned kamal-proxy running (image: '${image:-none}'); leaving it to kamal deploy"
    return
  fi
  if [[ $(printf '%s\n' "$required" "$running" | sort -V | head -n1) == "$required" ]]; then
    log "kamal-proxy $running satisfies the required $required"
    return
  fi

  log "::notice::Rebooting kamal-proxy: $running is older than the required $required"
  on_host "docker pull ${image%:*}:$required" >&2
  bundle exec kamal proxy reboot -y -c "$config"
  # A recreated proxy starts on kamal only; Open WebUI's network needs it too.
  "$ROOT_DIR/scripts/kamal/app_networks.sh" attach-proxy "deploy@${KAMAL_SERVER_IP:?}"
}

main "$@"
