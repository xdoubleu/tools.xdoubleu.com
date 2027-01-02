#!/usr/bin/env bash
# Moves kamal-proxy behind agentgateway once. When kamal-proxy still publishes
# host ports or still owns the app routes, it registers each running app's
# route, removes the gateway's old proxy service, reboots kamal-proxy without
# published ports and reattaches its networks. A no-op after the switch.
# Usage: cutover_gateway.sh HOST
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
MANIFEST="${APP_NETWORKS_MANIFEST:-$ROOT_DIR/infra/config/app-networks.json}"
APP_NETWORKS_SCRIPT="${APP_NETWORKS_SCRIPT:-$ROOT_DIR/scripts/kamal/app_networks.sh}"

usage() {
	echo "usage: $0 HOST" >&2
	exit 2
}
log() { echo "cutover-gateway: $*" >&2; }
on_host() { ssh "$1" "${@:2}"; }
manifest() { jq -r "$1" "$MANIFEST"; }

main() {
	[ $# -eq 1 ] || usage
	local host=$1 proxy publishes json services gateway needs=0 app service id prefix
	proxy=$(manifest '.proxy_container')
	prefix=$(manifest '.app_service_prefix')
	json=$(on_host "$host" "docker inspect --format '{{json .HostConfig.PortBindings}}' $proxy 2>/dev/null || true")
	[ -n "$json" ] || { log "no $proxy on $host; nothing to migrate"; return 0; }
	publishes=0
	if grep -q '"HostPort"' <<<"$json"; then publishes=1; needs=1; fi
	services=$(on_host "$host" "docker exec $proxy kamal-proxy list 2>/dev/null" | sed $'s/\033\\[[0-9;]*m//g' | awk 'NR > 1 { print $1 }')
	gateway=$(manifest '.gateway_service')
	if grep -qxF "$gateway-web" <<<"$services"; then needs=1; fi
	if [ "$needs" = 0 ]; then
		log "kamal-proxy is already internal and owns no gateway route; skipping"
		return 0
	fi

	log "moving kamal-proxy behind the gateway on $host"
	"$APP_NETWORKS_SCRIPT" attach-proxy "$host"

	if grep -qxF "$gateway-web" <<<"$services"; then
		on_host "$host" "docker exec $proxy kamal-proxy remove $gateway-web >/dev/null"
	fi
	for app in $(manifest '.apps[]'); do
		service="${prefix}${app}-web"
		if grep -qxF "$service" <<<"$services"; then continue; fi
		id=$(on_host "$host" "docker ps -q --filter label=service=${prefix}${app} --filter status=running | head -1")
		if [ -z "$id" ]; then
			log "no running $app container; its next deploy registers it"
			continue
		fi
		on_host "$host" "docker exec $proxy kamal-proxy deploy $service --target $id:8000 --host $app.xdoubleu.com --health-check-path /healthz --forward-headers=true --deploy-timeout=30s --drain-timeout=30s --buffer-requests=true --buffer-responses=true --tls=false"
	done

	if [ "$publishes" = 1 ]; then
		# Routes live in the proxy's config volume, so they survive the reboot.
		(cd "$ROOT_DIR" && bundle exec kamal proxy reboot -y -c infra/config/deploy.open-webui.yml)
		"$APP_NETWORKS_SCRIPT" attach-proxy "$host"
	fi
}

main "$@"
