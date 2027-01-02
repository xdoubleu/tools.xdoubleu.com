#!/usr/bin/env bash
# Exercises scripts/kamal/update_kamal_proxy.sh against a stubbed Kamal and host.
set -uo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
SCRIPT="$ROOT_DIR/scripts/kamal/update_kamal_proxy.sh"

fail=0
WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT
mkdir "$WORK/bin"

cat > "$WORK/bin/bundle" <<'SH'
#!/usr/bin/env bash
if [ "$2" = ruby ]; then echo "$REQUIRED"; else echo "$*" >> "$CALLS"; fi
SH
cat > "$WORK/bin/ssh" <<'SH'
#!/usr/bin/env bash
[ "$1" = deploy@192.0.2.1 ] || exit 2
case $2 in
  "docker network inspect "*) true ;;
  "docker network connect "*)
    echo "$2" >> "$CALLS"
    net=${2#docker network connect }
    net=${net% kamal-proxy}
    echo "$net" >> "$NETWORK_STATE" ;;
  "docker inspect --format '{{json .NetworkSettings.Networks}}' kamal-proxy")
    python3 - "$NETWORK_STATE" <<'PY'
import json, os, sys
path = sys.argv[1]
nets = {"kamal": {}}
if os.path.exists(path):
    nets.update({n: {} for n in open(path).read().split()})
print(json.dumps(nets))
PY
    ;;
  "docker inspect "*) [ "$IMAGE" != unreachable ] || exit 255; echo "$IMAGE" ;;
  "docker pull "*) echo "$2" >> "$CALLS"; [ -z "$PULL_FAILS" ] ;;
  *) exit 2 ;;
esac
SH
chmod +x "$WORK/bin/bundle" "$WORK/bin/ssh"

REBOOT='exec kamal proxy reboot -y -c infra/config/deploy.open-webui.yml'

# check NAME REQUIRED IMAGE STATUS CALLS: runs the script; STATUS is ok|fail,
# CALLS the expected pull and reboot, in order.
check() {
  local name=$1 status=ok
  : > "$WORK/calls"
  rm -f "$WORK/network"
  PATH="$WORK/bin:$PATH" CALLS="$WORK/calls" NETWORK_STATE="$WORK/network" REQUIRED=$2 IMAGE=$3 \
    PULL_FAILS=${PULL_FAILS:-} KAMAL_SERVER_IP=192.0.2.1 "$SCRIPT" infra/config/deploy.open-webui.yml > "$WORK/log" 2>&1 || status=fail
  if [ "$status" = "$4" ] && [ "$(cat "$WORK/calls")" = "$5" ]; then
    printf 'PASS: %s\n' "$name"
  else
    printf 'FAIL: %s (status %s)\n' "$name" "$status"
    cat "$WORK/calls" "$WORK/log"
    fail=1
  fi
}

P=basecamp/kamal-proxy
ATTACH="docker network connect open-webui kamal-proxy"
while IFS= read -r app; do
  ATTACH+="
docker network connect app-$app kamal-proxy"
done < <(jq -r '.apps[]' infra/config/app-networks.json)
check "older proxy: pull, reboot, attach Open WebUI and app networks" v0.10.5 "$P:v0.9.2" ok "docker pull $P:v0.10.5
$REBOOT
$ATTACH"
check "same version: untouched" v0.10.5 "$P:v0.10.5" ok ""
check "newer proxy, compared numerically: untouched" v0.9.2 "$P:v0.10.5" ok ""
check "no proxy container: left to kamal deploy" v0.10.5 "" ok ""
check "unversioned image: untouched" v0.10.5 "$P:latest" ok ""
check "unreachable host fails" v0.10.5 unreachable fail ""
check "unreadable required version fails" "" "$P:v0.9.2" fail ""
PULL_FAILS=1 check "failed pull never reboots" v0.10.5 "$P:v0.9.2" fail "docker pull $P:v0.10.5"

exit "$fail"
