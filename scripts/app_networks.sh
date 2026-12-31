#!/usr/bin/env bash
# Keeps the containers on the networks they need and takes apps off the shared
# kamal network once Kamal has booted them healthy. Kamal hooks run on the
# machine that deploys, so every Docker command goes over SSH.
# config/app-networks.json is the list of apps, pair networks and infrastructure
# attachments this script follows.
# Usage:
#   app_networks.sh attach-proxy HOST
#   app_networks.sh post-app-boot   # KAMAL_HOSTS and KAMAL_SERVICE from Kamal
#   app_networks.sh pre-app-boot    # KAMAL_HOSTS and KAMAL_SERVICE from Kamal
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
MANIFEST="${APP_NETWORKS_MANIFEST:-$ROOT_DIR/config/app-networks.json}"

usage() {
	echo "usage: $0 attach-proxy HOST | post-app-boot | pre-app-boot" >&2
	exit 2
}
log() { echo "app-networks: $*" >&2; }
on_host() { ssh "$host" "$@"; }

manifest() { jq -r "$@" "$MANIFEST"; }
apps() { manifest '.apps[]'; }
all_app_networks() { manifest '.apps[] | "app-\(.)"'; }
pairs_for() {
	manifest --arg app "$1" '.pairs[] | select(index($app) != null)
		| "pair-\(.[0])-\(.[1])"'
}
in_list() { grep -qxF "$1" <<<"$2"; }
app_for_service() {
	local prefix app
	prefix=$(manifest '.app_service_prefix')
	case $1 in "$prefix"*)
		app=${1#"$prefix"}
		if in_list "$app" "$(apps)"; then printf '%s' "$app"; fi
		;;
	esac
}
open_webui_network() { manifest '.open_webui_network'; }
proxy_container() { manifest '.proxy_container'; }
postgres_container() { manifest '.postgres_container'; }
postgres_alias() { manifest '.postgres_alias'; }
open_webui_postgres_alias() { manifest '.open_webui_postgres_alias'; }
kamal_network() { manifest '.kamal_network'; }

# Docker stores network names as keys with an Aliases array.
networks_json() { on_host "docker inspect --format '{{json .NetworkSettings.Networks}}' $1"; }
on_network() { jq -e --arg net "$2" 'has($net)' <<<"$1" >/dev/null; }
has_alias() {
	jq -e --arg net "$2" --arg alias "$3" \
		'(.[$net].Aliases // []) | index($alias) != null' <<<"$1" >/dev/null
}

# App and pair networks get one /24 from 10.210.0.0/16 by their manifest index,
# the same address as infra/main.tf, so the default Docker pools don't run out.
network_subnet() {
	jq -r --arg net "$1" '
		([.apps[] | "app-\(.)"] + [.pairs[] | "pair-\(.[0])-\(.[1])"]) as $names
		| ($names | index($net)) // empty
		| "10.210.\(.).0/24"
	' "$MANIFEST"
}

ensure_network() {
	local host=$1 net=$2 subnet
	if ! on_host "docker network inspect $net >/dev/null 2>&1"; then
		subnet=$(network_subnet "$net")
		if [ -n "$subnet" ]; then
			on_host "docker network create --subnet $subnet $net" >/dev/null ||
				{ log "could not create network $net on $host"; return 1; }
		else
			on_host "docker network create $net" >/dev/null ||
				{ log "could not create network $net on $host"; return 1; }
		fi
	fi
}

container_exists() {
	local host=$1
	on_host "docker inspect $2 >/dev/null 2>&1"
}
running_ids() {
	local host=$1
	on_host "docker ps -q --filter label=service=$2 --filter status=running"
}
require_running() {
	local ids
	ids=$(running_ids "$1" "$2")
	[ -n "$ids" ] || { log "no running container with service=$2 on $1"; return 1; }
	printf '%s\n' "$ids"
}

# connect_plain keeps an existing attachment; attach_aliased also makes sure the
# alias is on that network, reconnecting when the network was joined without it.
connect_plain() {
	local host=$1 id=$2 net=$3 alias=${4:-} json
	ensure_network "$host" "$net" || return 1
	json=$(networks_json "$id") || { log "cannot inspect $id on $host"; return 1; }
	if on_network "$json" "$net"; then return 0; fi
	if [ -n "$alias" ]; then
		on_host "docker network connect --alias $alias $net $id" ||
			{ log "could not connect $id to $net on $host"; return 1; }
	else
		on_host "docker network connect $net $id" ||
			{ log "could not connect $id to $net on $host"; return 1; }
	fi
	json=$(networks_json "$id")
	on_network "$json" "$net" ||
		{ log "$id is not on $net on $host after connecting"; return 1; }
}

attach_aliased() {
	local host=$1 id=$2 net=$3 alias=$4 json
	ensure_network "$host" "$net" || return 1
	json=$(networks_json "$id") || { log "cannot inspect $id on $host"; return 1; }
	if on_network "$json" "$net"; then
		if has_alias "$json" "$net" "$alias"; then return 0; fi
		on_host "docker network disconnect $net $id" ||
			{ log "could not reconnect $id on $net on $host"; return 1; }
	fi
	on_host "docker network connect --alias $alias $net $id" ||
		{ log "could not connect $id to $net as $alias on $host"; return 1; }
	json=$(networks_json "$id")
	on_network "$json" "$net" && has_alias "$json" "$net" "$alias" ||
		{ log "$id is not on $net as $alias on $host"; return 1; }
}

attach_proxy() {
	local host=$1 net proxy
	net=$(open_webui_network)
	proxy=$(proxy_container)
	ensure_network "$host" "$net" || return 1
	if ! container_exists "$host" "$proxy"; then
		log "no $proxy on $host; nothing to attach"
		return 0
	fi
	connect_plain "$host" "$proxy" "$net"
}

# A reused proxy (after a reboot) starts on kamal only; reconnect it to every app
# network it routes to, as well as Open WebUI's.
attach_proxy_all() {
	local host=$1 proxy app net
	attach_proxy "$host" || return 1
	proxy=$(proxy_container)
	container_exists "$host" "$proxy" || return 0
	for app in $(apps); do
		net="app-$app"
		connect_plain "$host" "$proxy" "$net" || return 1
	done
}

ensure_proxy_app() {
	local host=$1 net=$2 proxy
	proxy=$(proxy_container)
	container_exists "$host" "$proxy" ||
		{ log "$proxy is missing on $host"; return 1; }
	connect_plain "$host" "$proxy" "$net"
}

require_proxy() {
	local host=$1 net proxy json
	net=$(open_webui_network)
	proxy=$(proxy_container)
	container_exists "$host" "$proxy" ||
		{ log "$proxy is missing on $host"; return 1; }
	json=$(networks_json "$proxy") || { log "cannot inspect $proxy on $host"; return 1; }
	on_network "$json" "$net" ||
		{ log "$proxy is not on $net on $host"; return 1; }
}

ensure_postgres() {
	local host=$1 net=$2 alias=$3 pg
	pg=$(postgres_container)
	container_exists "$host" "$pg" ||
		{ log "Postgres container $pg is missing on $host"; return 1; }
	connect_plain "$host" "$pg" "$net" "$alias"
}

ensure_gateway() {
	local host=$1 net=$2 ids id service
	service=$(manifest '.gateway_service')
	ids=$(require_running "$host" "$service") || return 1
	for id in $ids; do
		connect_plain "$host" "$id" "$net" || return 1
	done
}

ensure_pocket_id() {
	local host=$1 net=$2 ids id service
	service=$(manifest '.pocket_id_service')
	ids=$(require_running "$host" "$service") || return 1
	for id in $ids; do
		attach_aliased "$host" "$id" "$net" pocket-id || return 1
	done
}

ensure_legacy_api() {
	local host=$1 net=$2 ids id service
	service=$(manifest '.legacy_api_service')
	ids=$(running_ids "$host" "$service")
	[ -n "$ids" ] || return 0
	for id in $ids; do
		connect_plain "$host" "$id" "$net" || return 1
	done
}

isolate_open_webui() {
	local host=$1 net kamal ids id json service
	net=$(open_webui_network)
	kamal=$(kamal_network)
	service=$(manifest '.open_webui_service')
	ensure_network "$host" "$net" || return 1
	ensure_postgres "$host" "$net" "$(open_webui_postgres_alias)" || return 1
	ids=$(require_running "$host" "$service") || return 1
	for id in $ids; do
		json=$(networks_json "$id") || { log "cannot inspect $id on $host"; return 1; }
		on_network "$json" "$net" ||
			{ log "$service container $id is not on $net on $host"; return 1; }
		if on_network "$json" "$kamal"; then
			on_host "docker network disconnect $kamal $id" ||
				{ log "could not disconnect $service container $id from $kamal on $host"; return 1; }
		fi
		json=$(networks_json "$id")
		if on_network "$json" "$kamal"; then
			log "$service container $id is still on $kamal on $host"
			return 1
		fi
		on_network "$json" "$net" ||
			{ log "$service container $id lost $net on $host"; return 1; }
	done
}

isolate_app() {
	local host=$1 app=$2 net kamal service ids id json pair pairs
	net="app-$app"
	kamal=$(kamal_network)
	service="$(manifest '.app_service_prefix')$app"
	pairs=$(pairs_for "$app")
	ensure_gateway "$host" "$net" || return 1
	ensure_postgres "$host" "$net" "$(postgres_alias)" || return 1
	if in_list "$app" "$(manifest '.pocket_id_apps[]')"; then
		ensure_pocket_id "$host" "$net" || return 1
	fi
	if in_list "$app" "$(manifest '.legacy_api_apps[]')"; then
		ensure_legacy_api "$host" "$net" || return 1
	fi
	ensure_proxy_app "$host" "$net" || return 1
	ids=$(require_running "$host" "$service") || return 1
	for id in $ids; do
		attach_aliased "$host" "$id" "$net" "$app" || return 1
		for pair in $pairs; do
			attach_aliased "$host" "$id" "$pair" "$app" || return 1
		done
		json=$(networks_json "$id")
		if on_network "$json" "$kamal"; then
			on_host "docker network disconnect $kamal $id" ||
				{ log "could not disconnect $service container $id from $kamal on $host"; return 1; }
		fi
		json=$(networks_json "$id")
		if on_network "$json" "$kamal"; then
			log "$service container $id is still on $kamal on $host"
			return 1
		fi
		on_network "$json" "$net" && has_alias "$json" "$net" "$app" ||
			{ log "$service container $id lost $net as $app on $host"; return 1; }
		for pair in $pairs; do
			on_network "$json" "$pair" && has_alias "$json" "$pair" "$app" ||
				{ log "$service container $id lost $pair as $app on $host"; return 1; }
		done
	done
}

reconcile_gateway() {
	local host=$1 service ids id net app
	service=$(manifest '.gateway_service')
	ids=$(require_running "$host" "$service") || return 1
	for app in $(apps); do
		net="app-$app"
		for id in $ids; do
			connect_plain "$host" "$id" "$net" || return 1
		done
	done
}

reconcile_pocket_id() {
	local host=$1 service ids id app net
	service=$(manifest '.pocket_id_service')
	ids=$(require_running "$host" "$service") || return 1
	for app in $(manifest '.pocket_id_apps[]'); do
		net="app-$app"
		for id in $ids; do
			attach_aliased "$host" "$id" "$net" pocket-id || return 1
		done
	done
}

reconcile_legacy_api() {
	local host=$1 service ids id app net
	service=$(manifest '.legacy_api_service')
	ids=$(require_running "$host" "$service") || return 1
	for app in $(manifest '.legacy_api_apps[]'); do
		net="app-$app"
		for id in $ids; do
			connect_plain "$host" "$id" "$net" || return 1
		done
	done
}

stop_service() {
	local host=$1 service=$2 ids
	ids=$(running_ids "$host" "$service")
	[ -n "$ids" ] || return 0
	on_host "docker stop $ids" >/dev/null
}

case ${1:-} in
attach-proxy)
	[ $# -eq 2 ] || usage
	host=$2
	attach_proxy_all "$host"
	;;
pre-app-boot)
	[ $# -eq 1 ] || usage
	[ -n "${KAMAL_HOSTS:-}" ] || { log "KAMAL_HOSTS is empty"; exit 1; }
	service=${KAMAL_SERVICE:-}
	[ -n "$service" ] || { log "KAMAL_SERVICE is empty"; exit 1; }
	IFS=, read -ra hosts <<<"$KAMAL_HOSTS"
	for h in "${hosts[@]}"; do
		host="deploy@$h"
		if [ "$service" = "$(manifest '.gateway_service')" ]; then
			# The gateway publishes the fixed public port; stop the old one before
			# Kamal starts the replacement, accepting a short gap.
			stop_service "$host" "$service" || exit 1
		fi
	done
	;;
post-app-boot)
	[ $# -eq 1 ] || usage
	[ -n "${KAMAL_HOSTS:-}" ] || { log "KAMAL_HOSTS is empty"; exit 1; }
	service=${KAMAL_SERVICE:-}
	[ -n "$service" ] || { log "KAMAL_SERVICE is empty"; exit 1; }
	IFS=, read -ra hosts <<<"$KAMAL_HOSTS"
	for h in "${hosts[@]}"; do
		host="deploy@$h"
		attach_proxy "$host"
		case $service in
		"$(manifest '.open_webui_service')")
			require_proxy "$host"
			isolate_open_webui "$host"
			;;
		"$(manifest '.gateway_service')")
			reconcile_gateway "$host"
			;;
		"$(manifest '.pocket_id_service')")
			reconcile_pocket_id "$host"
			;;
		"$(manifest '.legacy_api_service')")
			reconcile_legacy_api "$host"
			;;
		*)
			app=$(app_for_service "$service")
			if [ -n "$app" ]; then
				isolate_app "$host" "$app"
			else
				log "unknown service $service; only checked kamal-proxy"
			fi
			;;
		esac
	done
	;;
*) usage ;;
esac
