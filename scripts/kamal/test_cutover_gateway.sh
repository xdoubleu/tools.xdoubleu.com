#!/usr/bin/env bash
# Exercises scripts/kamal/cutover_gateway.sh against a stubbed host and Kamal.
set -uo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
SCRIPT="$ROOT_DIR/scripts/kamal/cutover_gateway.sh"

fail=0
WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT
mkdir "$WORK/bin"

cat > "$WORK/bin/ssh" <<'SH'
#!/usr/bin/env bash
[ "$1" = deploy@192.0.2.1 ] || exit 2
case $2 in
  "docker inspect --format '{{json .HostConfig.PortBindings}}' kamal-proxy 2>/dev/null || true")
    [ "$PORTS" = none ] || echo "$PORTS" ;;
  "docker exec kamal-proxy kamal-proxy list 2>/dev/null")
    printf '\033[1mService\033[0m Host\n'
    for service in $SERVICES; do printf '%s host\n' "$service"; done ;;
  "docker exec kamal-proxy kamal-proxy remove gateway-web >/dev/null")
    echo "remove gateway-web" >> "$CALLS" ;;
  "docker ps -q --filter label=service=tools-xdoubleu-com-"*)
    app=${2#*label=service=tools-xdoubleu-com-}
    app=${app%% *}
    echo "id-$app" ;;
  "docker exec kamal-proxy kamal-proxy deploy "*)
    echo "deploy ${2#docker exec kamal-proxy kamal-proxy deploy }" >> "$CALLS" ;;
  *) exit 2 ;;
esac
SH
cat > "$WORK/bin/bundle" <<'SH'
#!/usr/bin/env bash
echo "$*" >> "$CALLS"
SH
cat > "$WORK/app_networks.sh" <<'SH'
#!/usr/bin/env bash
echo "attach-proxy $2" >> "$CALLS"
SH
chmod +x "$WORK/bin/ssh" "$WORK/bin/bundle" "$WORK/app_networks.sh"

# check NAME PORTS SERVICES STATUS CALLS
check() {
  local name=$1 status=ok
  : > "$WORK/calls"
  PATH="$WORK/bin:$PATH" CALLS="$WORK/calls" PORTS="$2" SERVICES="$3" \
    APP_NETWORKS_SCRIPT="$WORK/app_networks.sh" KAMAL_SERVER_IP=192.0.2.1 \
    "$SCRIPT" deploy@192.0.2.1 > "$WORK/log" 2>&1 || status=$?
  [ "$status" = ok ] && status=ok
  if [ "$status" = "$4" ] && [ "$(cat "$WORK/calls")" = "$5" ]; then
    printf 'PASS: %s\n' "$name"
  else
    printf 'FAIL: %s (status %s)\n' "$name" "$status"
    cat "$WORK/calls" "$WORK/log"
    fail=1
  fi
}

check "no proxy: nothing to do" none "" ok ""

check "already internal without gateway route: skipped" "{}" "" ok ""

check "internal proxy still owning gateway hosts: move routes only" "{}" "gateway-web" ok "attach-proxy deploy@192.0.2.1
remove gateway-web
deploy tools-xdoubleu-com-alerts-web --target id-alerts:8000 --host alerts.xdoubleu.com --health-check-path /healthz --forward-headers=true --deploy-timeout=30s --drain-timeout=30s --buffer-requests=true --buffer-responses=true --tls=false
deploy tools-xdoubleu-com-books-web --target id-books:8000 --host books.xdoubleu.com --health-check-path /healthz --forward-headers=true --deploy-timeout=30s --drain-timeout=30s --buffer-requests=true --buffer-responses=true --tls=false
deploy tools-xdoubleu-com-connections-web --target id-connections:8000 --host connections.xdoubleu.com --health-check-path /healthz --forward-headers=true --deploy-timeout=30s --drain-timeout=30s --buffer-requests=true --buffer-responses=true --tls=false
deploy tools-xdoubleu-com-family-web --target id-family:8000 --host family.xdoubleu.com --health-check-path /healthz --forward-headers=true --deploy-timeout=30s --drain-timeout=30s --buffer-requests=true --buffer-responses=true --tls=false
deploy tools-xdoubleu-com-feeds-web --target id-feeds:8000 --host feeds.xdoubleu.com --health-check-path /healthz --forward-headers=true --deploy-timeout=30s --drain-timeout=30s --buffer-requests=true --buffer-responses=true --tls=false
deploy tools-xdoubleu-com-food-web --target id-food:8000 --host food.xdoubleu.com --health-check-path /healthz --forward-headers=true --deploy-timeout=30s --drain-timeout=30s --buffer-requests=true --buffer-responses=true --tls=false
deploy tools-xdoubleu-com-games-web --target id-games:8000 --host games.xdoubleu.com --health-check-path /healthz --forward-headers=true --deploy-timeout=30s --drain-timeout=30s --buffer-requests=true --buffer-responses=true --tls=false
deploy tools-xdoubleu-com-learningpaths-web --target id-learningpaths:8000 --host learningpaths.xdoubleu.com --health-check-path /healthz --forward-headers=true --deploy-timeout=30s --drain-timeout=30s --buffer-requests=true --buffer-responses=true --tls=false
deploy tools-xdoubleu-com-movies-web --target id-movies:8000 --host movies.xdoubleu.com --health-check-path /healthz --forward-headers=true --deploy-timeout=30s --drain-timeout=30s --buffer-requests=true --buffer-responses=true --tls=false
deploy tools-xdoubleu-com-polls-web --target id-polls:8000 --host polls.xdoubleu.com --health-check-path /healthz --forward-headers=true --deploy-timeout=30s --drain-timeout=30s --buffer-requests=true --buffer-responses=true --tls=false
deploy tools-xdoubleu-com-taste-web --target id-taste:8000 --host taste.xdoubleu.com --health-check-path /healthz --forward-headers=true --deploy-timeout=30s --drain-timeout=30s --buffer-requests=true --buffer-responses=true --tls=false
deploy tools-xdoubleu-com-todos-web --target id-todos:8000 --host todos.xdoubleu.com --health-check-path /healthz --forward-headers=true --deploy-timeout=30s --drain-timeout=30s --buffer-requests=true --buffer-responses=true --tls=false
deploy tools-xdoubleu-com-trains-web --target id-trains:8000 --host trains.xdoubleu.com --health-check-path /healthz --forward-headers=true --deploy-timeout=30s --drain-timeout=30s --buffer-requests=true --buffer-responses=true --tls=false"

check "published proxy: register apps, remove gateway route, reboot, reattach" "{\"443/tcp\":[{\"HostPort\":\"443\"}]}" "gateway-web" ok "attach-proxy deploy@192.0.2.1
remove gateway-web
deploy tools-xdoubleu-com-alerts-web --target id-alerts:8000 --host alerts.xdoubleu.com --health-check-path /healthz --forward-headers=true --deploy-timeout=30s --drain-timeout=30s --buffer-requests=true --buffer-responses=true --tls=false
deploy tools-xdoubleu-com-books-web --target id-books:8000 --host books.xdoubleu.com --health-check-path /healthz --forward-headers=true --deploy-timeout=30s --drain-timeout=30s --buffer-requests=true --buffer-responses=true --tls=false
deploy tools-xdoubleu-com-connections-web --target id-connections:8000 --host connections.xdoubleu.com --health-check-path /healthz --forward-headers=true --deploy-timeout=30s --drain-timeout=30s --buffer-requests=true --buffer-responses=true --tls=false
deploy tools-xdoubleu-com-family-web --target id-family:8000 --host family.xdoubleu.com --health-check-path /healthz --forward-headers=true --deploy-timeout=30s --drain-timeout=30s --buffer-requests=true --buffer-responses=true --tls=false
deploy tools-xdoubleu-com-feeds-web --target id-feeds:8000 --host feeds.xdoubleu.com --health-check-path /healthz --forward-headers=true --deploy-timeout=30s --drain-timeout=30s --buffer-requests=true --buffer-responses=true --tls=false
deploy tools-xdoubleu-com-food-web --target id-food:8000 --host food.xdoubleu.com --health-check-path /healthz --forward-headers=true --deploy-timeout=30s --drain-timeout=30s --buffer-requests=true --buffer-responses=true --tls=false
deploy tools-xdoubleu-com-games-web --target id-games:8000 --host games.xdoubleu.com --health-check-path /healthz --forward-headers=true --deploy-timeout=30s --drain-timeout=30s --buffer-requests=true --buffer-responses=true --tls=false
deploy tools-xdoubleu-com-learningpaths-web --target id-learningpaths:8000 --host learningpaths.xdoubleu.com --health-check-path /healthz --forward-headers=true --deploy-timeout=30s --drain-timeout=30s --buffer-requests=true --buffer-responses=true --tls=false
deploy tools-xdoubleu-com-movies-web --target id-movies:8000 --host movies.xdoubleu.com --health-check-path /healthz --forward-headers=true --deploy-timeout=30s --drain-timeout=30s --buffer-requests=true --buffer-responses=true --tls=false
deploy tools-xdoubleu-com-polls-web --target id-polls:8000 --host polls.xdoubleu.com --health-check-path /healthz --forward-headers=true --deploy-timeout=30s --drain-timeout=30s --buffer-requests=true --buffer-responses=true --tls=false
deploy tools-xdoubleu-com-taste-web --target id-taste:8000 --host taste.xdoubleu.com --health-check-path /healthz --forward-headers=true --deploy-timeout=30s --drain-timeout=30s --buffer-requests=true --buffer-responses=true --tls=false
deploy tools-xdoubleu-com-todos-web --target id-todos:8000 --host todos.xdoubleu.com --health-check-path /healthz --forward-headers=true --deploy-timeout=30s --drain-timeout=30s --buffer-requests=true --buffer-responses=true --tls=false
deploy tools-xdoubleu-com-trains-web --target id-trains:8000 --host trains.xdoubleu.com --health-check-path /healthz --forward-headers=true --deploy-timeout=30s --drain-timeout=30s --buffer-requests=true --buffer-responses=true --tls=false
exec kamal proxy reboot -y -c infra/config/deploy.open-webui.yml
attach-proxy deploy@192.0.2.1"

exit "$fail"
