#!/usr/bin/env bash
# Tests the app network model on a real Docker daemon with stand-in apps: every
# app leaves kamal, reaches only its own and allowed pair networks, and the
# gateway, Postgres, Pocket ID, Prometheus and kamal-proxy stay attached.
# Usage: test_app_network_topology.sh IMAGE   (an image with python3, e.g. Open WebUI's)
set -euo pipefail
cd "$(dirname "$0")/.."
image=${1:?image}

manifest=config/app-networks.json
work=$(mktemp -d)
fakebin="$work/bin"
mkdir -p "$fakebin"
cat > "$fakebin/ssh" <<'SH'
#!/usr/bin/env bash
shift
exec bash -c "$*"
SH
chmod +x "$fakebin/ssh"

# Use test container names for the two fixed containers so a local Docker can
# keep its own.
python3 - "$manifest" "$work/manifest.json" <<'PY'
import json, sys
m = json.load(open(sys.argv[1]))
m["proxy_container"] = "topo-proxy"
m["postgres_container"] = "topo-postgres"
json.dump(m, open(sys.argv[2], "w"))
PY
test_manifest="$work/manifest.json"
created="$work/created"
preexisting="$work/preexisting"
: > "$created"
: > "$preexisting"

cleanup() {
	for c in $(docker ps -aq --filter name=topo-); do
		docker rm -f "$c" >/dev/null 2>&1 || true
	done
	for n in kamal open-webui topo-monitoring \
		$(jq -r '.pairs[] | "pair-\(.[0])-\(.[1])"' "$manifest") \
		$(jq -r '.apps[] | "app-" + .' "$manifest"); do
		grep -qxF "$n" "$preexisting" || docker network rm "$n" >/dev/null 2>&1 || true
	done
	rm -rf "$work"
}
trap cleanup EXIT
fail() { echo "FAIL: $1" >&2; exit 1; }

ensure_network() { # ensure_network NET SUBNET
	if docker network inspect "$1" >/dev/null 2>&1; then
		echo "$1" >> "$preexisting"
	else
		docker network create --subnet "$2" "$1" >/dev/null
		echo "$1" >> "$created"
	fi
}

apps=()
while IFS= read -r line; do apps+=("$line"); done < <(jq -r '.apps[]' "$manifest")
pairs=()
while IFS= read -r line; do pairs+=("$line"); done < <(jq -r '.pairs[] | join(" ")' "$manifest")
pocket_apps=()
while IFS= read -r line; do pocket_apps+=("$line"); done < <(jq -r '.pocket_id_apps[]' "$manifest")
metrics_apps=()
while IFS= read -r line; do metrics_apps+=("$line"); done < <(jq -r '.metrics_apps[]' "$manifest")
legacy_apps=()
while IFS= read -r line; do legacy_apps+=("$line"); done < <(jq -r '.legacy_api_apps[]' "$manifest")
pair_names=()
for pair in "${pairs[@]}"; do
	read -r a b <<<"$pair"
	pair_names+=("pair-$a-$b")
done
idx=0
for app in "${apps[@]}"; do
	ensure_network "app-$app" "10.210.$idx.0/24"
	idx=$((idx + 1))
done
for net in "${pair_names[@]}"; do
	ensure_network "$net" "10.210.$idx.0/24"
	idx=$((idx + 1))
done
ensure_network kamal 10.210.250.0/24
ensure_network open-webui 10.210.251.0/24
ensure_network topo-monitoring 10.210.252.0/24

server_py='
import http.server, os, socketserver, threading, time
class Handler(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200); self.end_headers(); self.wfile.write(b"ok")
    def do_POST(self):
        self.send_response(200); self.end_headers(); self.wfile.write(b"ok")
    def log_message(self, *args): pass
class Server(socketserver.ThreadingTCPServer):
    allow_reuse_address = True
    daemon_threads = True
for port in map(int, os.environ["PORTS"].split(",")):
    threading.Thread(
        target=Server(("0.0.0.0", port), Handler).serve_forever, daemon=True
    ).start()
while True: time.sleep(3600)
'
start_py() { # start_py NAME LABEL PORTS [docker run options...]
	local name=$1 label=$2 ports=$3
	shift 3
	local args=(run -d --name "$name" --entrypoint python3 -e "PORTS=$ports")
	[ -z "$label" ] || args+=(--label "service=$label")
	docker "${args[@]}" "$@" "$image" -c "$server_py" >/dev/null
}

postgres_image=$(sed -n 's/^ *image: //p' infra/postgres-compose.yml)
start_postgres() {
	local args=(run -d --name topo-postgres -e POSTGRES_HOST_AUTH_METHOD=trust)
	[ $# -eq 0 ] || args+=("$@")
	docker "${args[@]}" "$postgres_image" >/dev/null
	until docker exec topo-postgres pg_isready -q -h 127.0.0.1; do sleep 1; done
}

run_hook() {
	PATH="$fakebin:$PATH" APP_NETWORKS_MANIFEST="$test_manifest" \
		KAMAL_HOSTS=local KAMAL_SERVICE="$1" \
		scripts/app_networks.sh post-app-boot
}

networks_of() {
	docker inspect -f '{{json .NetworkSettings.Networks}}' "$1" |
		python3 -c 'import json,sys; print(" ".join(sorted(json.load(sys.stdin))))'
}
aliases_of() {
	docker inspect -f '{{json .NetworkSettings.Networks}}' "$1" |
		python3 -c 'import json,sys; print(" ".join(sorted(json.load(sys.stdin)[sys.argv[1]]["Aliases"] or [])))' "$2"
}
can_connect() { # CONTAINER HOST PORT [TIMEOUT]
	docker exec "$1" python3 -c '
import socket, sys
s = socket.socket()
s.settimeout(float(sys.argv[3]))
try:
    s.connect((sys.argv[1], int(sys.argv[2])))
except OSError:
    sys.exit(1)
' "$2" "$3" "${4:-3}"
}
cannot_connect() { ! can_connect "$@"; }
cannot_resolve() {
	! docker exec "$1" python3 -c '
import socket, sys
try:
    socket.getaddrinfo(sys.argv[1], int(sys.argv[2]))
except OSError:
    sys.exit(1)
' "$2" "$3" 2>/dev/null
}
can_http() {
	docker exec "$1" python3 -c '
import sys, urllib.request
r = urllib.request.urlopen(sys.argv[1], timeout=3)
assert r.status == 200, r.status
' "$2"
}
wait_http() {
	for _ in $(seq 30); do
		can_http "$1" "$2" && return 0
		sleep 1
	done
	fail "$2 did not answer from $1"
}

start_postgres --network kamal
start_py topo-gateway gateway 3000 --network kamal
start_py topo-pocket-id pocket-id 1411 --network kamal --network-alias pocket-id
start_py topo-api tools-xdoubleu-com-api 8000 --network kamal
start_py topo-proxy "" 8080 --network kamal
start_py topo-open-webui open-webui 8080 --network kamal --network open-webui
start_py topo-prometheus prometheus 9090 --network topo-monitoring --network kamal --network app-alerts
start_py topo-alertmanager alertmanager 9093 --network topo-monitoring --network-alias alertmanager
for app in "${apps[@]}"; do
	start_py "topo-$app" "tools-xdoubleu-com-$app" "8000,8002,8003" \
		--network kamal --network "app-$app" --network-alias "$app"
done
for app in "${apps[@]}"; do
	wait_http "topo-$app" "http://127.0.0.1:8000/healthz"
done

echo "==> hooks"
run_hook gateway
run_hook pocket-id
run_hook tools-xdoubleu-com-api
for app in "${apps[@]}"; do
	run_hook "tools-xdoubleu-com-$app"
done
run_hook open-webui

echo "==> app networks and aliases"
for app in "${apps[@]}"; do
	networks=$(networks_of "topo-$app")
	expected="app-$app"
	for pair in "${pairs[@]}"; do
		read -r a b <<<"$pair"
		[ "$a" = "$app" ] || [ "$b" = "$app" ] || continue
		expected+=" pair-$a-$b"
	done
	expected=$(tr ' ' '\n' <<<"$expected" | sort | tr '\n' ' ' | sed 's/ $//')
	[ "$networks" = "$expected" ] ||
		fail "$app is on '$networks', expected '$expected'"
	for net in app-$app $(for pair in "${pairs[@]}"; do read -r a b <<<"$pair"; [ "$a" = "$app" ] || [ "$b" = "$app" ] || continue; echo "pair-$a-$b"; done); do
		aliases=$(aliases_of "topo-$app" "$net")
		grep -qw "$app" <<<"$aliases" || fail "$app is not an alias on $net"
	done
done

echo "==> allowed calls, refused non-allowed calls"
for pair in "${pairs[@]}"; do
	read -r a b <<<"$pair"
	can_http "topo-$a" "http://$b:8002/link" || fail "$a cannot reach $b:8002"
	can_http "topo-$b" "http://$a:8002/link" || fail "$b cannot reach $a:8002"
done
probe_forbidden() { # app; probes refuse non-allowed names, aliases and raw IPs
	local app=$1 forbidden="" other="" raw_ip log candidate name
	for candidate in "${apps[@]}"; do
		[ "$candidate" = "$app" ] && continue
		if ! jq -e --arg a "$app" --arg b "$candidate" \
			'.pairs | any(. as $p | ($p == [$a,$b]) or ($p == [$b,$a]))' "$manifest" >/dev/null; then
			forbidden+="${forbidden:+,}$candidate"
			[ -n "$other" ] || other=$candidate
		fi
	done
	for name in open-webui-db open-webui alertmanager; do
		forbidden+=",$name"
	done
	if ! printf '%s\n' "${pocket_apps[@]}" | grep -qx "$app"; then
		forbidden+=",pocket-id"
	fi
	raw_ip=$(docker inspect -f "{{(index .NetworkSettings.Networks \"app-$other\").IPAddress}}" "topo-$other")
	log="$work/probe-$app.log"
	docker exec -i "topo-$app" python3 - "$forbidden" "$raw_ip" >"$log" 2>&1 <<'PROBE' &
import concurrent.futures, socket, sys
names = [n for n in sys.argv[1].split(",") if n]
raw_ip = sys.argv[2]
def resolves(name):
    try:
        socket.getaddrinfo(name, 8002)
    except OSError:
        return None
    return name
def connects(ip):
    s = socket.socket()
    s.settimeout(1)
    try:
        s.connect((ip, 8002))
    except OSError:
        return False
    return True
with concurrent.futures.ThreadPoolExecutor(max_workers=len(names) + 1) as ex:
    bad = [n for n in ex.map(resolves, names) if n]
    if raw_ip and ex.submit(connects, raw_ip).result():
        bad.append(raw_ip)
if bad:
    print("reached: " + " ".join(bad), file=sys.stderr)
    sys.exit(1)
PROBE
	printf '%s' "$!" > "$work/probe-$app.pid"
}

for app in "${apps[@]}"; do
	probe_forbidden "$app"
done
for app in "${apps[@]}"; do
	wait "$(cat "$work/probe-$app.pid")" ||
		fail "$app: $(cat "$work/probe-$app.log")"
done

echo "==> Postgres, Pocket ID, legacy api"
for app in "${apps[@]}"; do
	can_connect "topo-$app" postgres 5432 ||
		fail "$app cannot reach Postgres at postgres"
done
for app in "${pocket_apps[@]}"; do
	can_connect "topo-$app" pocket-id 1411 ||
		fail "$app cannot reach Pocket ID"
done
for app in "${apps[@]}"; do
	if ! printf '%s\n' "${pocket_apps[@]}" | grep -qx "$app"; then
		cannot_resolve "topo-$app" pocket-id 1411 ||
			fail "$app resolves Pocket ID without using it"
	fi
done
for app in "${legacy_apps[@]}"; do
	can_connect topo-api "$app" 8002 ||
		fail "old api cannot reach $app:8002"
done

echo "==> gateway, Open WebUI, Prometheus"
for app in "${apps[@]}"; do
	can_http topo-gateway "http://$app:8000/healthz" ||
		fail "gateway cannot reach $app"
done
[ "$(networks_of topo-open-webui)" = "open-webui" ] ||
	fail "Open WebUI is on '$(networks_of topo-open-webui)'"
can_connect topo-open-webui open-webui-db 5432 ||
	fail "Open WebUI cannot reach Postgres at open-webui-db"
networks_of topo-proxy | grep -qw open-webui ||
	fail "kamal-proxy is not on open-webui"
can_connect topo-proxy topo-open-webui 8080 ||
	fail "kamal-proxy cannot reach Open WebUI"
for app in "${apps[@]}"; do
	networks_of topo-proxy | grep -qw "app-$app" ||
		fail "kamal-proxy is not on app-$app"
	can_http topo-proxy "http://$app:8000/healthz" ||
		fail "kamal-proxy cannot reach $app"
done
for app in "${metrics_apps[@]}"; do
	can_http topo-prometheus "http://$app:8003/metrics" ||
		fail "Prometheus cannot scrape $app"
done
monitoring_ip=$(docker inspect -f '{{(index .NetworkSettings.Networks "topo-monitoring").IPAddress}}' topo-prometheus)
for app in "${apps[@]}"; do
	cannot_connect "topo-$app" "$monitoring_ip" 9090 1 ||
		fail "$app can reach the monitoring network"
done
for app in "${apps[@]}"; do
	! docker network inspect topo-monitoring --format '{{range .Containers}}{{.Name}} {{end}}' |
		grep -qw "topo-$app" || fail "$app is on the monitoring network"
done

echo "==> recreate gateway, Pocket ID, kamal-proxy, Postgres"
docker rm -f topo-gateway >/dev/null
start_py topo-gateway gateway 3000 --network kamal
run_hook gateway
for app in "${apps[@]}"; do
	can_http topo-gateway "http://$app:8000/healthz" ||
		fail "recreated gateway cannot reach $app"
done
docker rm -f topo-pocket-id >/dev/null
start_py topo-pocket-id pocket-id 1411 --network kamal --network-alias pocket-id
run_hook pocket-id
for app in "${pocket_apps[@]}"; do
	can_connect "topo-$app" pocket-id 1411 ||
		fail "recreated Pocket ID is unreachable from $app"
done
docker rm -f topo-proxy >/dev/null
start_py topo-proxy "" 8080 --network kamal
run_hook tools-xdoubleu-com-polls
networks_of topo-proxy | grep -qw open-webui ||
	fail "recreated kamal-proxy did not join open-webui"
networks_of topo-proxy | grep -qw app-polls ||
	fail "recreated kamal-proxy did not join app-polls"
PATH="$fakebin:$PATH" APP_NETWORKS_MANIFEST="$test_manifest" \
	scripts/app_networks.sh attach-proxy local
for app in "${apps[@]}"; do
	networks_of topo-proxy | grep -qw "app-$app" ||
		fail "attach-proxy did not join kamal-proxy to app-$app"
done
docker rm -f topo-postgres >/dev/null
start_postgres --network kamal
for app in "${apps[@]}"; do
	docker network connect --alias postgres "app-$app" topo-postgres
done
docker network connect --alias open-webui-db open-webui topo-postgres
for app in "${apps[@]}"; do
	can_connect "topo-$app" postgres 5432 ||
		fail "$app loses Postgres after recreation"
done
can_connect topo-open-webui open-webui-db 5432 ||
	fail "Open WebUI loses Postgres after recreation"

echo "ok"
