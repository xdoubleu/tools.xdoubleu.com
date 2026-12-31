#!/usr/bin/env bash
# Exercises scripts/open_webui_network.sh against a stubbed host and Docker.
set -uo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SCRIPT="$ROOT_DIR/scripts/open_webui_network.sh"

fail=0
WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT
mkdir "$WORK/bin" "$WORK/state"

cat > "$WORK/bin/ssh" <<'SH'
#!/usr/bin/env bash
set -u
[ "$1" = deploy@192.0.2.1 ] || exit 2
cmd=$2
case "$cmd" in
  "docker network inspect open-webui >/dev/null")
    [ "${NETWORK_MISSING:-}" = 1 ] && exit 1
    ;;
  "docker inspect kamal-proxy >/dev/null 2>&1")
    [ -f "$STATE/kamal-proxy.nets" ] || exit 1
    ;;
  "docker inspect --format '{{json .NetworkSettings.Networks}}' "*)
    name=${cmd##* }
    [ -f "$STATE/$name.nets" ] || exit 1
    awk 'BEGIN{printf "{"} {printf "%s\"%s\":{}", (NR>1?",":""), $0} END{print "}"}' "$STATE/$name.nets"
    ;;
  "docker network connect open-webui kamal-proxy")
    echo "connect kamal-proxy" >> "$CALLS"
    [ "${CONNECT_FAILS:-}" = 1 ] && exit 1
    echo open-webui >> "$STATE/kamal-proxy.nets"
    ;;
  "docker ps -q --filter label=service=open-webui --filter status=running")
    cat "$STATE/running" 2>/dev/null
    ;;
  "docker network disconnect kamal "*)
    id=${cmd##* }
    echo "disconnect $id" >> "$CALLS"
    [ "${DISCONNECT_FAILS:-}" = 1 ] && exit 1
    [ "${DISCONNECT_NOOP:-}" = 1 ] && exit 0
    grep -vx kamal "$STATE/$id.nets" > "$STATE/$id.tmp" || true
    mv "$STATE/$id.tmp" "$STATE/$id.nets"
    ;;
  *)
    echo "unexpected ssh command: $cmd" >&2
    exit 2
    ;;
esac
exit 0
SH
chmod +x "$WORK/bin/ssh"

nets() { tr '\n' ' ' < "$WORK/state/$1.nets" | sed 's/ $//'; }

# check NAME STATUS CALLS: runs post-app-boot with the state already set up,
# then checks its exit status and SSH calls.
check() {
  local name=$1 status=ok
  : > "$WORK/calls"
  PATH="$WORK/bin:$PATH" STATE="$WORK/state" CALLS="$WORK/calls" \
    KAMAL_HOSTS=${HOSTS:-192.0.2.1} KAMAL_SERVICE=${SERVICE:-api} \
    NETWORK_MISSING=${NETWORK_MISSING:-} CONNECT_FAILS=${CONNECT_FAILS:-} \
    DISCONNECT_FAILS=${DISCONNECT_FAILS:-} DISCONNECT_NOOP=${DISCONNECT_NOOP:-} \
    "$SCRIPT" post-app-boot > "$WORK/log" 2>&1 || status=fail
  if [ "$status" = "$2" ] && [ "$(cat "$WORK/calls")" = "$3" ]; then
    printf 'PASS: %s\n' "$name"
  else
    printf 'FAIL: %s (status %s)\n' "$name" "$status"
    cat "$WORK/calls" "$WORK/log"
    fail=1
  fi
}

reset() {
  rm -rf "${WORK:?}/state"
  mkdir "$WORK/state"
  printf 'kamal\n' > "$WORK/state/kamal-proxy.nets"
}

reset
check "other deploys attach the proxy" ok "connect kamal-proxy"
[ "$(nets kamal-proxy)" = "kamal open-webui" ] || { echo "FAIL: proxy not attached"; fail=1; }

reset
printf 'kamal\nopen-webui\n' > "$WORK/state/kamal-proxy.nets"
check "other deploys leave an attached proxy alone" ok ""

reset
SERVICE=open-webui
printf 'kamal\n' > "$WORK/state/kamal-proxy.nets"
printf 'kamal\nopen-webui\n' > "$WORK/state/webui-1.nets"
echo webui-1 > "$WORK/state/running"
check "open-webui boot attaches the proxy, then leaves kamal" ok "connect kamal-proxy
disconnect webui-1"
[ "$(nets webui-1)" = "open-webui" ] || { echo "FAIL: open-webui still on kamal"; fail=1; }

reset
printf 'kamal\nopen-webui\n' > "$WORK/state/kamal-proxy.nets"
printf 'open-webui\n' > "$WORK/state/webui-1.nets"
echo webui-1 > "$WORK/state/running"
check "an already isolated open-webui is left alone" ok ""

reset
printf 'kamal\n' > "$WORK/state/kamal-proxy.nets"
printf 'kamal\nopen-webui\n' > "$WORK/state/webui-1.nets"
echo webui-1 > "$WORK/state/running"
CONNECT_FAILS=1 check "a proxy that won't attach keeps open-webui on kamal" fail "connect kamal-proxy"
[ "$(nets webui-1)" = "kamal open-webui" ] || { echo "FAIL: open-webui was moved"; fail=1; }

reset
printf 'kamal\nopen-webui\n' > "$WORK/state/kamal-proxy.nets"
printf 'kamal\nopen-webui\n' > "$WORK/state/webui-1.nets"
echo webui-1 > "$WORK/state/running"
DISCONNECT_FAILS=1 check "a failed disconnect fails the deploy" fail "disconnect webui-1"
[ "$(nets webui-1)" = "kamal open-webui" ] || { echo "FAIL: unexpected disconnect"; fail=1; }

reset
printf 'kamal\nopen-webui\n' > "$WORK/state/kamal-proxy.nets"
printf 'kamal\nopen-webui\n' > "$WORK/state/webui-1.nets"
echo webui-1 > "$WORK/state/running"
DISCONNECT_NOOP=1 check "a disconnect that left kamal still fails the deploy" fail "disconnect webui-1"

reset
printf 'kamal\nopen-webui\n' > "$WORK/state/kamal-proxy.nets"
printf 'kamal\n' > "$WORK/state/webui-1.nets"
echo webui-1 > "$WORK/state/running"
check "open-webui not started on its network fails without disconnecting" fail ""

reset
printf 'kamal\nopen-webui\n' > "$WORK/state/kamal-proxy.nets"
: > "$WORK/state/running"
check "no running open-webui fails" fail ""

reset
rm "$WORK/state/kamal-proxy.nets"
printf 'kamal\nopen-webui\n' > "$WORK/state/webui-1.nets"
echo webui-1 > "$WORK/state/running"
check "missing kamal-proxy fails before disconnecting open-webui" fail ""
[ "$(nets webui-1)" = "kamal open-webui" ] || { echo "FAIL: open-webui was moved without a proxy"; fail=1; }

reset
printf 'kamal\nopen-webui\n' > "$WORK/state/kamal-proxy.nets"
NETWORK_MISSING=1 check "missing open-webui network fails" fail ""

exit "$fail"
