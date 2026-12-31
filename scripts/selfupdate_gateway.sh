#!/usr/bin/env bash
# Updates the public gateway on the server it runs on: starts the new image on a
# temporary local port first and refuses it while unhealthy, then swaps it onto
# the public port. If it turns unhealthy after the swap, the old container is
# started again. A short outage during the swap is accepted because the gateway
# holds the fixed public port. Runs on the server, as deploy (docker access).
# Usage: selfupdate_gateway.sh NEW_IMAGE [VERSION]
# Env: PORT (443), TEMP_PORT (4443), HEALTH_TIMEOUT (30), GRACE_SECONDS (15)
set -euo pipefail

log() { echo "selfupdate-gateway: $*" >&2; }
die() { log "$*"; exit 1; }
docker() { command docker "$@"; }

main() {
	[ $# -eq 1 ] || [ $# -eq 2 ] || { echo "usage: $0 NEW_IMAGE [VERSION]" >&2; exit 2; }
	local image=$1 port=${PORT:-443} temp_port=${TEMP_PORT:-4443}
	local health_timeout=${HEALTH_TIMEOUT:-30} grace=${GRACE_SECONDS:-15}
	local old new version env_file networks network
	old=$(docker ps -q --filter label=service=gateway --filter status=running | sed -n 1p)
	[ -n "$old" ] || die "no running gateway container"

	version=${2:-${image##*:}}
	new="gateway-web-$version"
	[ "$new" != "$(docker inspect --format '{{.Name}}' "$old" | sed 's#^/##')" ] ||
		die "new version $version is the running version"

	docker image inspect "$image" >/dev/null 2>&1 || docker pull "$image" ||
		die "cannot pull $image"
	if docker inspect "$new" >/dev/null 2>&1; then
		die "container $new already exists"
	fi

	env_file=$(mktemp)
	# shellcheck disable=SC2064 # expanded now so the path is fixed
	trap "rm -f '$env_file'" EXIT
	chmod 600 "$env_file"
	env_json=$(docker inspect --format '{{json .Config.Env}}' "$old")
	python3 - "$env_file" "$version" "$new" "$env_json" <<'PY'
import json, sys
path, version, name, raw = sys.argv[1:5]
env = json.loads(raw)
with open(path, "w") as out:
    for item in env:
        key, _, value = item.partition("=")
        if key == "KAMAL_VERSION":
            value = version
        elif key == "KAMAL_CONTAINER_NAME":
            value = name
        # Our entrypoint decodes literal \n, as Kamal's env file writes it.
        out.write(key + "=" + value.replace("\n", "\\n") + "\n")
PY

	networks=$(docker inspect --format '{{json .NetworkSettings.Networks}}' "$old" |
		python3 -c 'import json,sys; print(" ".join(json.load(sys.stdin)))')

	create() { # create NAME PUBLISH...
		local name=$1 publish=$2
		docker create --name "$name" --restart unless-stopped --network kamal \
			--memory 128m --cap-drop ALL --security-opt no-new-privileges --pids-limit 512 \
			--log-driver json-file --log-opt max-size=10m --log-opt max-file=3 \
			--label service=gateway --label role=web \
			--env-file "$env_file" -p "$publish" "$image" >/dev/null
		for network in $networks; do
			[ "$network" = kamal ] || docker network connect "$network" "$name" >/dev/null
		done
	}
	status_of() {
		docker inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Running}}{{end}}' "$1" 2>/dev/null || echo missing
	}
	healthy() { # waits up to TIMEOUT for the container to become healthy
		local name=$1 timeout=$2 waited=0 status
		while [ "$waited" -lt "$((timeout * 2))" ]; do
			status=$(status_of "$name")
			case $status in
			healthy | true) return 0 ;;
			missing | exited | dead | unhealthy) return 1 ;;
			esac
			sleep 0.5
			waited=$((waited + 1))
		done
		return 1
	}
	monitor() { # keeps checking for SECONDS; catches a version that breaks later
		local name=$1 seconds=$2 waited=0 status
		while [ "$waited" -lt "$((seconds * 2))" ]; do
			sleep 0.5
			status=$(status_of "$name")
			[ "$status" = healthy ] || [ "$status" = true ] || return 1
			waited=$((waited + 1))
		done
		return 0
	}

	# 1. Check the new image on a temporary loopback port. A broken image never
	# touches the public port or the running container.
	create gateway-next "$temp_port:443"
	docker start gateway-next >/dev/null
	if ! healthy gateway-next "$health_timeout"; then
		docker rm -f gateway-next >/dev/null 2>&1 || true
		die "new version $version is unhealthy on the temporary port; old gateway kept"
	fi
	docker rm -f gateway-next >/dev/null

	# 2. Swap onto the public port. Stop the old first so the new one can bind.
	create "$new" "$port:443"
	docker stop -t 10 "$old" >/dev/null
	if ! docker start "$new" >/dev/null; then
		docker rm -f "$new" >/dev/null 2>&1 || true
		docker start "$old" >/dev/null
		die "new version $version did not start; old gateway restored"
	fi

	# 3. Keep watching for the grace period; a version that breaks after the
	# swap is removed and the old container comes back automatically.
	if ! healthy "$new" "$health_timeout" || ! monitor "$new" "$grace"; then
		docker rm -f "$new" >/dev/null 2>&1 || true
		docker start "$old" >/dev/null
		if healthy "$old" "$health_timeout"; then
			die "new version $version became unhealthy; old gateway restored"
		fi
		die "new version $version became unhealthy and the old gateway did not recover"
	fi

	log "updated gateway to $version ($image)"
}

main "$@"
