#!/usr/bin/env bash
# Starts an app's image on an empty database and waits until it says it works. A
# build alone doesn't show what the container lacks.
# Usage: scripts/images/check_app_starts.sh <image> <app>
set -euo pipefail
image=${1:?image} app=${2:?app}
name=starts-$app-$$
# The version that production runs.
postgres=$(grep -oE 'postgres:[0-9]+@sha256:[0-9a-f]+' "$(dirname "$0")/../../infra/postgres-compose.yml")

stop() {
	docker rm -fv "$name" "$name-db" >/dev/null 2>&1 || true
	docker network rm "$name" >/dev/null 2>&1 || true
}
trap stop EXIT

docker network create "$name" >/dev/null
docker run -d --name "$name-db" --network "$name" -e POSTGRES_HOST_AUTH_METHOD=trust \
	"$postgres" >/dev/null
# As in production, but with keys that open nothing.
docker run -d --name "$name" --network "$name" --memory 256m \
	-e ENV=production -e RELEASE=check \
	-e DB_DSN="postgres://postgres@$name-db:5432/postgres?sslmode=disable" \
	-e GATEWAY_KEY="$(openssl rand -hex 32)" \
	-e ENCRYPTION_KEY="$(openssl rand -base64 32)" \
	"$image" >/dev/null

for _ in $(seq 60); do
	state=$(docker inspect -f '{{.State.Status}} {{.State.Health.Status}}' "$name")
	case $state in
	'running healthy')
		echo "$app starts"
		exit 0
		;;
	running*) sleep 1 ;;
	*) break ;;
	esac
done
echo "$app doesn't start ($state):" >&2
docker logs --tail 30 "$name" >&2
exit 1
