#!/usr/bin/env bash
# Tests Pocket ID and Open WebUI with throwaway data the way Kamal updates
# them: the version at git ref $1 (default: this one) runs, then this one
# starts next to it. Sign-in must work before, and on the new version after.
# Settings come from infra/config/deploy.*.yml.
set -euo pipefail
cd "$(dirname "$0")/../.."
base=${1:-HEAD}
./scripts/kamal/test_app_networks.sh

id=http://pocket-id.test:1411
# Pocket ID accepts a plain-HTTP callback only on .localhost; sign_in maps it.
ai=http://ai.localhost:8080
net=services-test
owui_net=services-test-open-webui
work=$(mktemp -d)
cleanup() {
	for n in "$net" "$owui_net"; do
		docker ps -aq --filter "network=$n" | xargs -r docker rm -fv >/dev/null
		docker network rm "$n" >/dev/null 2>&1 || true
	done
	rm -rf "$work"
}
trap cleanup EXIT
fail() {
	echo "FAIL: $1" >&2
	for n in "$net" "$owui_net"; do
		docker ps -a --filter "network=$n" --format '{{.Names}} {{.Status}}' >&2
		for c in $(docker ps -aq --filter "network=$n"); do docker logs --tail 30 "$c" >&2; done
	done
	exit 1
}

# Built as the deploy does. A service that is new has no version at $2 yet.
image() { { git show "$2:infra/services/$1/Dockerfile" 2>/dev/null || cat "infra/services/$1/Dockerfile"; } | docker build -q -; }

# start <service> <container> <image>
start() {
	case "$1" in
	pocket-id)
		# The runtime stack's env, not a Kamal config.
		cp infra/runtime/pocket-id.env "$work/$1.env"
		printf '%s\n' --cap-drop=ALL --security-opt=no-new-privileges --pids-limit=512 >"$work/$1.flags"
		;;
	open-webui)
		python3 - "$1" >"$work/$1.env" <<-'PY'
			import sys, yaml
			clear = yaml.safe_load(open(f"infra/config/deploy.{sys.argv[1]}.yml"))["env"]["clear"]
			for key, value in clear.items():
			    print(f"{key}={str(value).lower() if isinstance(value, bool) else value}")
		PY
		# The same limits as live, so a service that needs a right it doesn't get fails here.
		python3 - "$1" >"$work/$1.flags" <<-'PY'
			import sys, yaml
			options = yaml.safe_load(open(f"infra/config/deploy.{sys.argv[1]}.yml"))["servers"]["web"]["options"]
			for key in ("cap-drop", "security-opt", "pids-limit"):
			    print(f"--{key}={options[key]}")
		PY
		;;
	esac
	sed -i.bak -e "s#https://id.xdoubleu.com#$id#" -e "s#https://ai.xdoubleu.com#$ai#" "$work/$1.env"
	local networks=(--network "$net")
	[ "$1" = open-webui ] && networks+=(--network "$owui_net")
	# shellcheck disable=SC2046 # one flag per line, without spaces
	docker run -d --name "$net-$2" "${networks[@]}" $(cat "$work/$1.flags") --env-file "$work/$1.env" --env-file "$work/secrets" \
		"${@:4}" --network-alias "$2.test" "$3" >/dev/null
}
curl_in_on() { local n=$1; shift; docker run --rm -i --network "$n" --entrypoint sh "$@"; }
curl_in() { curl_in_on "$net" "$@"; }
wait_for() {
	for _ in $(seq 90); do
		curl_in "$webui" -c "curl -fs -o /dev/null http://$1" </dev/null && return 0
		sleep 2
	done
	fail "$1 is not healthy"
}

# sign_in <open-webui container> [network] [address]: prints the owner's role
# there, after uploading a file and reading back every file, also those the
# other version uploaded. The defaults are the app network and <container>.test.
sign_in() {
	local code network=${2:-$net} target=${3:-$1.test}
	code=$(docker exec "$pocket_id" /app/pocket-id one-time-access-token owner 2>/dev/null | sed -n 's#.*/lc/##p')
	curl_in_on "$network" -e CODE="$code" -e ID="$id" -e AI="$ai" -e TARGET="$target" "$webui" <<'EOF'
cd /tmp
ai() { curl -sS --connect-to "ai.localhost:8080:$TARGET:8080" -b jar -c jar "$@"; }
cookies() { tr -d '\r' <"$1" | sed -n 's/^[Ss]et-[Cc]ookie: \([^;]*\).*/\1/p' | paste -sd ';' -; }
# By hand: its cookies are HTTPS-only and this is plain HTTP.
curl -sS -D id -o /dev/null -H 'Content-Type: application/json' -d "{\"token\":\"$CODE\"}" "$ID/api/one-time-access-token"
to_id=$(ai -o /dev/null -w '%{redirect_url}' "$AI/oauth/oidc/login")
back=$(curl -sS -H "Cookie: $(cookies id)" -o /dev/null -w '%{redirect_url}' "$to_id")
ai -D callback -o /dev/null "$back"
token=$(cookies callback | tr ';' '\n' | sed -n 's/^token=//p')
ai -H "Origin: $AI" -H "Authorization: Bearer $token" -F "file=@id;filename=$TARGET.txt" -o /dev/null "$AI/api/v1/files/?process=false"
for file in $(ai -H "Authorization: Bearer $token" "$AI/api/v1/files/" | grep -o '"id":"[0-9a-f-]\{36\}"' | cut -d '"' -f 4); do
	ai -f -H "Authorization: Bearer $token" -o /dev/null "$AI/api/v1/files/$file/content" || echo "can't read file $file"
done
ai -H "Authorization: Bearer $token" "$AI/api/v1/auths/" | sed -n 's/.*"role":"\([a-z]*\)".*/\1/p'
EOF
}

key=$(openssl rand -hex 32)
cat >"$work/secrets" <<EOF
STATIC_API_KEY=$key
ENCRYPTION_KEY=$(openssl rand -base64 32)
DB_CONNECTION_STRING=postgres://postgres:test@postgres:5432/pocket_id
WEBUI_SECRET_KEY=test
DATABASE_URL=postgresql://postgres:test@open-webui-db:5432/open_webui
S3_ENDPOINT=http://r2.test:9000
S3_ENDPOINT_URL=http://r2.test:9000
S3_ACCESS_KEY_ID=test
S3_SECRET_ACCESS_KEY=testtest
S3_FORCE_PATH_STYLE=true
S3_ADDRESSING_STYLE=path
SMTP_ENABLED=false
EOF
webui=$(image open-webui HEAD)

docker network create "$net" >/dev/null
docker network create "$owui_net" >/dev/null
# Stands in for R2.
docker run -d --name "$net-r2" --network "$net" --network-alias r2.test --entrypoint sh \
	rclone/rclone:1.72@sha256:0eb18825ac9732c21c11d654007170572bbd495352bb6dbb624f18e4f462c496 \
	-c 'mkdir -p /r2/pocket-id /r2/open-webui && exec rclone serve s3 --addr :9000 --auth-key test,testtest /r2' >/dev/null
docker run -d --name "$net-postgres" --network "$net" --network-alias postgres -e POSTGRES_PASSWORD=test \
	"$(sed -n 's/^ *image: //p' infra/postgres-compose.yml)" >/dev/null
docker network connect --alias open-webui-db "$owui_net" "$net-postgres"
# Over TCP: the image's setup phase only answers on the socket.
until docker exec "$net-postgres" pg_isready -q -h 127.0.0.1; do sleep 1; done
docker exec "$net-postgres" psql -qU postgres -c 'create database pocket_id' -c 'create database open_webui'

echo "==> live versions"
start pocket-id pocket-id-old "$(image pocket-id "$base")" --network-alias pocket-id.test
pocket_id=$net-pocket-id-old
start open-webui open-webui-old "$(image open-webui "$base")"
wait_for pocket-id-old.test:1411/healthz
KEY=$key ID=$id AI=$ai docker run --rm -i --network "$net" -e KEY -e ID -e AI --entrypoint python3 "$webui" - <<'PY'
import json, os, urllib.request
def api(method, path, body):
    req = urllib.request.Request(f"{os.environ['ID']}/api/admin/{path}", json.dumps(body).encode(), method=method,
        headers={"X-API-Key": os.environ["KEY"], "Content-Type": "application/json"})
    return json.load(urllib.request.urlopen(req))
group = api("POST", "user-groups", {"name": "open_webui_admins", "friendlyName": "Open WebUI admins"})["id"]
api("POST", "users", {"username": "owner", "firstName": "Owner", "displayName": "Owner", "email": "owner@example.com",
    "emailVerified": True, "isAdmin": True, "userGroupIds": [group]})
api("POST", "clients", {"id": "open-webui", "name": "Open WebUI", "isPublic": True, "pkceEnabled": True,
    "skipConsent": True, "isGroupRestricted": True, "callbackURLs": [os.environ["AI"] + "/oauth/oidc/callback"]})
api("PUT", f"user-groups/{group}/allowed-clients", {"clientIds": ["open-webui"]})
PY
wait_for open-webui-old.test:8080/health
[ "$(sign_in open-webui-old)" = admin ] || fail "sign-in on the live versions"
code=$(curl_in "$webui" -c "curl -s -o /dev/null -w '%{http_code}' -H 'Content-Type: application/json' \
	-d '{\"email\":\"a@example.com\",\"password\":\"x\"}' http://open-webui-old.test:8080/api/v1/auths/signin")
[ "$code" = 403 ] || fail "password sign-in is not off: $code"

echo "==> new Open WebUI next to the old one (rolling)"
start open-webui open-webui-new "$(image open-webui HEAD)"
wait_for open-webui-new.test:8080/health
[ "$(sign_in open-webui-old)" = admin ] || fail "the old version broke while the new one started"
[ "$(sign_in open-webui-new)" = admin ] || fail "sign-in on the new Open WebUI"

echo "==> new Pocket ID replacing the old one (single replica)"
docker rm -f "$net-pocket-id-old" >/dev/null
start pocket-id pocket-id-new "$(image pocket-id HEAD)" --network-alias pocket-id.test
pocket_id=$net-pocket-id-new
wait_for pocket-id-new.test:1411/healthz
[ "$(sign_in open-webui-new)" = admin ] || fail "sign-in after replacing Pocket ID"

echo "==> files are in R2"
# Not grep -q: it stops at the first match, and pipefail then fails on find's broken pipe.
in_r2() { docker exec "$net-r2" find /r2 -type f | grep "$1" >/dev/null || fail "no $1 in R2"; }
in_r2 /r2/pocket-id/
in_r2 /r2/open-webui/[^/]*open-webui-old.test.txt
in_r2 /r2/open-webui/[^/]*open-webui-new.test.txt

echo "==> Open WebUI's own network"
# Pocket ID and R2 are public in production; give them names on Open WebUI's
# network too. Apps stay only on the app network.
docker network connect --alias pocket-id.test "$owui_net" "$net-pocket-id-new"
docker network connect --alias r2.test "$owui_net" "$net-r2"
docker run -d --name "$net-app" --network "$net" --network-alias app.test --entrypoint python3 "$webui" \
	-m http.server 8080 >/dev/null
wait_for app.test:8080/
# What the post-app-boot hook does to the healthy container.
docker network disconnect "$net" "$net-open-webui-new"
docker inspect -f '{{json .NetworkSettings.Networks}}' "$net-open-webui-new" | grep -q "\"$owui_net\":" ||
	fail "new Open WebUI left its own network"
if docker inspect -f '{{json .NetworkSettings.Networks}}' "$net-open-webui-new" | grep -q "\"$net\":"; then
	fail "new Open WebUI is still on the app network"
fi
# Postgres reaches it by the name that only exists on this network.
docker exec "$net-open-webui-new" python3 -c 'import socket; socket.create_connection(("open-webui-db", 5432), 5).close()' ||
	fail "Open WebUI can't reach Postgres at open-webui-db"
docker exec "$net-app" python3 -c 'import socket, sys
try: socket.getaddrinfo("open-webui-db", 5432)
except OSError: sys.exit(0)
sys.exit(1)' || fail "open-webui-db resolves on the app network"
# An app on the app network can't be reached from Open WebUI.
app_ip=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$net-app")
docker exec "$net-open-webui-new" python3 - "$app_ip" <<'APP' || fail "Open WebUI can reach an app"
import socket, sys
s = socket.socket()
s.settimeout(3)
try:
    s.connect((sys.argv[1], 8080))
except OSError:
    sys.exit(0)
sys.exit(1)
APP
[ "$(sign_in open-webui-new "$owui_net" "$net-open-webui-new")" = admin ] ||
	fail "sign-in after leaving the app network"

echo "==> app network topology"
scripts/kamal/test_app_network_topology.sh "$webui"
echo ok
