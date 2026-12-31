#!/usr/bin/env bash
# Keeps kamal-proxy attached to Open WebUI's network and takes Open WebUI off
# the shared kamal network once Kamal has booted it healthy. Kamal hooks run on
# the machine that deploys, so every Docker command goes over SSH.
# Usage:
#   open_webui_network.sh attach-proxy HOST
#   open_webui_network.sh isolate HOST
#   open_webui_network.sh post-app-boot   # KAMAL_HOSTS and KAMAL_SERVICE from Kamal
set -euo pipefail

usage() {
	echo "usage: $0 attach-proxy HOST | isolate HOST | post-app-boot" >&2
	exit 2
}
log() { echo "open-webui-network: $*" >&2; }
on_host() { ssh "$host" "$@"; }
has_network() { grep -q "\"$1\":" <<<"$2"; }

# Docker stores network names as keys in NetworkSettings.Networks.
networks() {
	on_host "docker inspect --format '{{json .NetworkSettings.Networks}}' $1"
}

attach_proxy() {
	local host=$1
	on_host "docker network inspect open-webui >/dev/null" ||
		{ log "the open-webui network does not exist on $host"; return 1; }
	if ! on_host "docker inspect kamal-proxy >/dev/null 2>&1"; then
		log "no kamal-proxy on $host; nothing to attach"
		return 0
	fi
	if has_network open-webui "$(networks kamal-proxy)"; then
		return 0
	fi
	on_host "docker network connect open-webui kamal-proxy" ||
		{ log "could not attach kamal-proxy to open-webui on $host"; return 1; }
	has_network open-webui "$(networks kamal-proxy)" ||
		{ log "kamal-proxy is still not on open-webui on $host"; return 1; }
}

require_proxy_attached() {
	local host=$1
	if ! on_host "docker inspect kamal-proxy >/dev/null 2>&1"; then
		log "kamal-proxy is missing on $host"
		return 1
	fi
	has_network open-webui "$(networks kamal-proxy)" ||
		{ log "kamal-proxy is not on open-webui on $host"; return 1; }
}

isolate() {
	local host=$1
	local ids id nets
	ids=$(on_host "docker ps -q --filter label=service=open-webui --filter status=running")
	[ -n "$ids" ] || { log "no running open-webui container on $host"; return 1; }
	for id in $ids; do
		nets=$(networks "$id")
		has_network open-webui "$nets" ||
			{ log "open-webui container $id is not on open-webui on $host"; return 1; }
		if has_network kamal "$nets"; then
			on_host "docker network disconnect kamal $id" ||
				{ log "could not disconnect open-webui container $id from kamal on $host"; return 1; }
		fi
		nets=$(networks "$id")
		if has_network kamal "$nets"; then
			log "open-webui container $id is still on kamal on $host"
			return 1
		fi
		has_network open-webui "$nets" ||
			{ log "open-webui container $id lost open-webui on $host"; return 1; }
	done
}

case ${1:-} in
attach-proxy)
	[ $# -eq 2 ] || usage
	attach_proxy "$2"
	;;
isolate)
	[ $# -eq 2 ] || usage
	isolate "$2"
	;;
post-app-boot)
	[ $# -eq 1 ] || usage
	[ -n "${KAMAL_HOSTS:-}" ] || { log "KAMAL_HOSTS is empty"; exit 1; }
	IFS=, read -ra hosts <<<"$KAMAL_HOSTS"
	for h in "${hosts[@]}"; do
		attach_proxy "deploy@$h"
		if [ "${KAMAL_SERVICE:-}" = open-webui ]; then
			# Do not cut Open WebUI off from kamal before the proxy can reach it.
			require_proxy_attached "deploy@$h"
			isolate "deploy@$h"
		fi
	done
	;;
*)
	usage
	;;
esac
