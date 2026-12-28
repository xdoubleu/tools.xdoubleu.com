#!/usr/bin/env bash
# Tests Pocket ID and Open WebUI with throwaway data the way Kamal updates
# them: the version at git ref $1 (default: this one) runs, then this one
# starts next to it. Sign-in must work before, and on the new version after.
# Settings come from config/deploy.*.yml.
set -euo pipefail
cd "$(dirname "$0")/.."
base=${1:-HEAD}

id=http://pocket-id.test:1411
# Pocket ID accepts a plain-HTTP callback only on .localhost; sign_in maps it.
ai=http://ai.localhost:8080
net=services-test
work=$(mktemp -d)
cleanup() {
	docker ps -aq --filter "network=$net" | xargs -r docker rm -fv >/dev/null
	docker network rm "$net" >/dev/null 2>&1 || true
	rm -rf "$work"
}
trap cleanup EXIT
fail() {
	echo "FAIL: $1" >&2
	docker ps -a --filter "network=$net" --format '{{.Names}} {{.Status}}' >&2
	for c in $(docker ps -aq --filter "network=$net"); do docker logs --tail 30 "$c" >&2; done
	exit 1
}

# Built as the deploy does. A service that is new has no version at $2 yet.
image() { { git show "$2:services/$1/Dockerfile" 2>/dev/null || cat "services/$1/Dockerfile"; } | docker build -q -; }

# start <service> <container> <image>
start() {
	python3 - "$1" >"$work/$1.env" <<-'PY'
		import sys, yaml
		clear = yaml.safe_load(open(f"config/deploy.{sys.argv[1]}.yml"))["env"]["clear"]
		for key, value in clear.items():
		    print(f"{key}={str(value).lower() if isinstance(value, bool) else value}")
	PY
	# The same limits as live, so a service that needs a right it doesn't get fails here.
	python3 - "$1" >"$work/$1.flags" <<-'PY'
		import sys, yaml
		options = yaml.safe_load(open(f"config/deploy.{sys.argv[1]}.yml"))["servers"]["web"]["options"]
		for key in ("cap-drop", "security-opt", "pids-limit"):
		    print(f"--{key}={options[key]}")
	PY
	sed -i.bak -e "s#https://id.xdoubleu.com#$id#" -e "s#https://ai.xdoubleu.com#$ai#" "$work/$1.env"
	# shellcheck disable=SC2046 # one flag per line, without spaces
	docker run -d --name "$net-$2" --network "$net" $(cat "$work/$1.flags") --env-file "$work/$1.env" --env-file "$work/secrets" \
		"${@:4}" --network-alias "$2.test" "$3" >/dev/null
}
curl_in() { docker run --rm -i --network "$net" --entrypoint sh "$@"; }
wait_for() {
	for _ in $(seq 90); do
		curl_in "$webui" -c "curl -fs -o /dev/null http://$1" </dev/null && return 0
		sleep 2
	done
	fail "$1 is not healthy"
}

# sign_in <open-webui container>: prints the owner's role there, after uploading
# a file and reading back every file, also those the other version uploaded.
sign_in() {
	local code
	code=$(docker exec "$net-pocket-id-old" /app/pocket-id one-time-access-token owner 2>/dev/null | sed -n 's#.*/lc/##p')
	curl_in -e CODE="$code" -e ID="$id" -e AI="$ai" -e TARGET="$1.test" "$webui" <<'EOF'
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
DATABASE_URL=postgresql://postgres:test@postgres:5432/open_webui
S3_ENDPOINT=http://r2.test:9000
S3_ENDPOINT_URL=http://r2.test:9000
S3_ACCESS_KEY_ID=test
S3_SECRET_ACCESS_KEY=testtest
S3_BUCKET=services
S3_BUCKET_NAME=services
S3_FORCE_PATH_STYLE=true
S3_ADDRESSING_STYLE=path
SMTP_ENABLED=false
EOF
webui=$(image open-webui HEAD)

docker network create "$net" >/dev/null
# Stands in for R2.
docker run -d --name "$net-r2" --network "$net" --network-alias r2.test --entrypoint sh \
	rclone/rclone:1.72@sha256:0eb18825ac9732c21c11d654007170572bbd495352bb6dbb624f18e4f462c496 \
	-c 'mkdir -p /r2/services && exec rclone serve s3 --addr :9000 --auth-key test,testtest /r2' >/dev/null
docker run -d --name "$net-postgres" --network "$net" --network-alias postgres -e POSTGRES_PASSWORD=test \
	"$(sed -n 's/^ *image: //p' infra/postgres-compose.yml)" >/dev/null
# Over TCP: the image's setup phase only answers on the socket.
until docker exec "$net-postgres" pg_isready -q -h 127.0.0.1; do sleep 1; done
docker exec "$net-postgres" psql -qU postgres -c 'create database pocket_id' -c 'create database open_webui'

echo "==> live versions"
start pocket-id pocket-id-old "$(image pocket-id "$base")" --network-alias pocket-id.test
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

echo "==> new versions next to them"
start pocket-id pocket-id-new "$(image pocket-id HEAD)"
start open-webui open-webui-new "$(image open-webui HEAD)"
wait_for pocket-id-new.test:1411/healthz
wait_for open-webui-new.test:8080/health
[ "$(sign_in open-webui-old)" = admin ] || fail "the old versions broke while the new ones started"
docker network disconnect "$net" "$net-pocket-id-old"
docker network connect "$net" "$net-pocket-id-old"
docker network disconnect "$net" "$net-pocket-id-new"
docker network connect --alias pocket-id.test --alias pocket-id-new.test "$net" "$net-pocket-id-new"
[ "$(sign_in open-webui-new)" = admin ] || fail "sign-in on the new versions"

echo "==> files are in R2"
# Not grep -q: it stops at the first match, and pipefail then fails on find's broken pipe.
in_r2() { docker exec "$net-r2" find /r2/services -type f | grep "$1" >/dev/null || fail "no $1 in R2"; }
in_r2 services/pocket-id/
in_r2 services/open-webui/.*open-webui-old.test.txt
in_r2 services/open-webui/.*open-webui-new.test.txt
echo ok
