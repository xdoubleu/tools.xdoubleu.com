#!/usr/bin/env bash
# Exercises scripts/kamal/app_networks.sh against a stubbed host and Docker.
set -uo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
SCRIPT="$ROOT_DIR/scripts/kamal/app_networks.sh"

fail=0
WORK=$(mktemp -d)
STATE="$WORK/state.json"
trap 'rm -rf "$WORK"' EXIT
mkdir "$WORK/bin"

cat > "$WORK/bin/ssh" <<'PY'
#!/usr/bin/env python3
import json, os, re, sys
[host, cmd] = sys.argv[1], sys.argv[2]
if host != "deploy@192.0.2.1":
    sys.exit(2)
path = os.environ["STATE"]
state = json.load(open(path))
calls = state["calls"]
containers = state["containers"]
networks = state["networks"]

def save():
    json.dump(state, open(path, "w"))

def log(call):
    calls.append(call)
    save()

def fail_connect():
    sub = os.environ.get("FAIL_CONNECT_SUBSTR", "")
    return bool(sub) and sub in cmd

def fail_disconnect():
    sub = os.environ.get("FAIL_DISCONNECT_SUBSTR", "")
    return bool(sub) and sub in cmd

m = re.fullmatch(r"docker network inspect (\S+) >/dev/null 2>&1", cmd)
if m:
    sys.exit(0 if m.group(1) in networks else 1)

m = re.fullmatch(r"docker network create (?:--subnet \S+ )?(\S+)", cmd)
if m:
    log("create " + m.group(1))
    if m.group(1) not in networks:
        networks.append(m.group(1))
    save()
    sys.exit(0)

m = re.fullmatch(r"docker inspect (\S+) >/dev/null 2>&1", cmd)
if m:
    sys.exit(0 if m.group(1) in containers else 1)

m = re.fullmatch(r"docker inspect --format '\{\{json \.NetworkSettings\.Networks\}\}' (\S+)", cmd)
if m:
    if m.group(1) not in containers:
        sys.exit(1)
    print(json.dumps({
        net: {"Aliases": aliases}
        for net, aliases in containers[m.group(1)]["networks"].items()
    }))
    sys.exit(0)

m = re.fullmatch(r"docker network connect (?:--alias (\S+) )?(\S+) (\S+)", cmd)
if m:
    alias, net, cid = m.groups()
    log("connect " + ("--alias %s " % alias if alias else "") + net + " " + cid)
    if fail_connect():
        sys.exit(1)
    if cid not in containers:
        sys.exit(1)
    if net in containers[cid]["networks"]:
        sys.exit(1)
    containers[cid]["networks"][net] = [alias] if alias else []
    save()
    sys.exit(0)

m = re.fullmatch(r"docker network disconnect (\S+) (\S+)", cmd)
if m:
    net, cid = m.groups()
    log("disconnect " + net + " " + cid)
    if fail_disconnect():
        sys.exit(1)
    noop = os.environ.get("NOOP_DISCONNECT_SUBSTR", "")
    if noop and noop in cmd:
        sys.exit(0)
    if cid not in containers or net not in containers[cid]["networks"]:
        sys.exit(1)
    del containers[cid]["networks"][net]
    save()
    sys.exit(0)

m = re.fullmatch(r"docker ps -q --filter label=service=(\S+) --filter status=running", cmd)
if m:
    for cid, c in containers.items():
        if c.get("service") == m.group(1) and c.get("running", True):
            print(cid)
    sys.exit(0)

m = re.fullmatch(r"docker stop (.+)", cmd)
if m:
    log("stop " + m.group(1))
    for cid in m.group(1).split():
        if cid in containers:
            containers[cid]["running"] = False
    save()
    sys.exit(0)

print("unexpected ssh command: " + cmd, file=sys.stderr)
sys.exit(2)
PY
chmod +x "$WORK/bin/ssh"

apps='["alerts","books","connections","family","feeds","food","games","learningpaths","movies","polls","taste","todos","trains"]'
write_state() { # write_state <python snippet operating on s>
  python3 - "$STATE" "$1" <<'PY'
import json, sys
apps = ["alerts","books","connections","family","feeds","food","games","learningpaths","movies","polls","taste","todos","trains"]
pairs = [
    ("alerts","connections"), ("books","learningpaths"), ("books","taste"),
    ("connections","family"), ("connections","feeds"), ("connections","games"),
    ("connections","learningpaths"), ("family","food"), ("family","movies"),
    ("family","taste"), ("feeds","learningpaths"), ("feeds","taste"),
    ("games","taste"), ("learningpaths","todos"), ("movies","taste"),
]
networks = ["kamal", "open-webui"] + ["app-" + a for a in apps] + ["pair-%s-%s" % p for p in pairs]
containers = {
    "kamal-proxy": {"networks": {"kamal": []}},
    "gateway-1": {"service": "gateway", "networks": {"kamal": []}},
    "pocket-id-1": {"service": "pocket-id", "networks": {"kamal": ["pocket-id"]}},
    "postgres-postgres-1": {"networks": {"kamal": ["postgres"]}},
    "open-webui-1": {"service": "open-webui", "networks": {"kamal": [], "open-webui": []}},
}
for app in apps:
    containers["app-%s-1" % app] = {
        "service": "tools-xdoubleu-com-" + app,
        "networks": {"kamal": [app], "app-" + app: []},
    }
s = {"networks": networks, "containers": containers, "calls": []}
exec(sys.argv[2])
json.dump(s, open(sys.argv[1], "w"))
PY
}

reset() { write_state ''; }
calls() { python3 -c 'import json,sys; print("\n".join(json.load(open(sys.argv[1]))["calls"]))' "$STATE"; }
nets_of() {
  python3 -c 'import json,sys; s=json.load(open(sys.argv[1])); print(" ".join(sorted(s["containers"][sys.argv[2]]["networks"])))' "$STATE" "$1"
}
aliases_of() {
  python3 -c 'import json,sys; s=json.load(open(sys.argv[1])); print(" ".join(sorted(s["containers"][sys.argv[2]]["networks"].get(sys.argv[3], []))))' "$STATE" "$1" "$2"
}

# check NAME STATUS CALLS: runs post-app-boot on the prepared state.
check() {
  local name=$1 status=ok
  PATH="$WORK/bin:$PATH" STATE="$STATE" KAMAL_HOSTS=192.0.2.1 KAMAL_SERVICE=${SERVICE:-api} \
    FAIL_CONNECT_SUBSTR=${FAIL_CONNECT_SUBSTR:-} \
    FAIL_DISCONNECT_SUBSTR=${FAIL_DISCONNECT_SUBSTR:-} \
    NOOP_DISCONNECT_SUBSTR=${NOOP_DISCONNECT_SUBSTR:-} \
    "$SCRIPT" "${SUB:-post-app-boot}" > "$WORK/log" 2>&1 || status=fail
  if [ "$status" = "$2" ] && [ "$(calls)" = "$3" ]; then
    printf 'PASS: %s\n' "$name"
  else
    printf 'FAIL: %s (status %s)\n' "$name" "$status"
    cat "$WORK/log" >&2
    echo "calls:"; calls >&2
    fail=1
  fi
}

reset
SERVICE=tools-xdoubleu-com-food
check "food boot attaches infra and its pair, then leaves kamal" ok "connect open-webui kamal-proxy
connect app-food gateway-1
connect --alias postgres app-food postgres-postgres-1
connect --alias pocket-id app-food pocket-id-1
connect app-food kamal-proxy
disconnect app-food app-food-1
connect --alias food app-food app-food-1
connect --alias food pair-family-food app-food-1
disconnect kamal app-food-1"
[ "$(nets_of app-food-1)" = "app-food pair-family-food" ] || { echo "FAIL: food networks: $(nets_of app-food-1)"; fail=1; }
[ "$(aliases_of app-food-1 app-food)" = "food" ] || { echo "FAIL: food alias on own network"; fail=1; }
[ "$(aliases_of app-food-1 pair-family-food)" = "food" ] || { echo "FAIL: food alias on pair network"; fail=1; }

reset
write_state '
s["containers"]["kamal-proxy"]["networks"]["open-webui"] = []
s["containers"]["kamal-proxy"]["networks"]["app-food"] = []
s["containers"]["gateway-1"]["networks"]["app-food"] = []
s["containers"]["postgres-postgres-1"]["networks"]["app-food"] = ["postgres"]
s["containers"]["pocket-id-1"]["networks"]["app-food"] = ["pocket-id"]
s["containers"]["app-food-1"]["networks"] = {"app-food": ["food"], "pair-family-food": ["food"]}
'
check "an already isolated food is left alone" ok ""

reset
write_state '
s["containers"]["kamal-proxy"]["networks"]["open-webui"] = []
'
SERVICE=gateway
check "gateway boot joins every app network" ok "connect app-alerts gateway-1
connect app-books gateway-1
connect app-connections gateway-1
connect app-family gateway-1
connect app-feeds gateway-1
connect app-food gateway-1
connect app-games gateway-1
connect app-learningpaths gateway-1
connect app-movies gateway-1
connect app-polls gateway-1
connect app-taste gateway-1
connect app-todos gateway-1
connect app-trains gateway-1"
[ "$(nets_of gateway-1)" = "app-alerts app-books app-connections app-family app-feeds app-food app-games app-learningpaths app-movies app-polls app-taste app-todos app-trains kamal" ] || { echo "FAIL: gateway networks"; fail=1; }

reset
write_state '
s["containers"]["kamal-proxy"]["networks"]["open-webui"] = []
'
SERVICE=pocket-id
check "pocket-id boot joins only the app networks that need it" ok "connect --alias pocket-id app-alerts pocket-id-1
connect --alias pocket-id app-books pocket-id-1
connect --alias pocket-id app-connections pocket-id-1
connect --alias pocket-id app-food pocket-id-1
connect --alias pocket-id app-todos pocket-id-1"
[ "$(nets_of pocket-id-1)" = "app-alerts app-books app-connections app-food app-todos kamal" ] || { echo "FAIL: pocket-id networks"; fail=1; }

reset
SERVICE=open-webui
check "open-webui boot attaches proxy and Postgres, then leaves kamal" ok "connect open-webui kamal-proxy
connect --alias open-webui-db open-webui postgres-postgres-1
disconnect kamal open-webui-1"
[ "$(nets_of open-webui-1)" = "open-webui" ] || { echo "FAIL: open-webui networks"; fail=1; }

reset
write_state '
s["containers"]["kamal-proxy"]["networks"]["open-webui"] = []
s["containers"]["gateway-1"]["networks"]["app-food"] = []
s["containers"]["postgres-postgres-1"]["networks"]["app-food"] = ["postgres"]
s["containers"]["pocket-id-1"]["networks"]["app-food"] = ["pocket-id"]
s["containers"]["app-food-1"]["networks"] = {"app-food": [], "kamal": ["food"]}
'
SERVICE=tools-xdoubleu-com-food
FAIL_CONNECT_SUBSTR="pair-family-food app-food-1" check "a failed pair attach keeps food on kamal" fail "connect app-food kamal-proxy
disconnect app-food app-food-1
connect --alias food app-food app-food-1
connect --alias food pair-family-food app-food-1"
python3 - "$STATE" <<'PY' || { echo "FAIL: food left kamal after pair failure"; fail=1; }
import json, sys
s = json.load(open(sys.argv[1]))
assert "kamal" in s["containers"]["app-food-1"]["networks"]
PY

reset
write_state '
s["containers"]["kamal-proxy"]["networks"]["open-webui"] = []
s["containers"]["gateway-1"]["networks"]["app-food"] = []
s["containers"]["postgres-postgres-1"]["networks"]["app-food"] = ["postgres"]
s["containers"]["pocket-id-1"]["networks"]["app-food"] = ["pocket-id"]
s["containers"]["app-food-1"]["networks"] = {"app-food": ["food"], "pair-family-food": ["food"], "kamal": ["food"]}
'
SERVICE=tools-xdoubleu-com-food
FAIL_DISCONNECT_SUBSTR="disconnect kamal app-food-1" check "a failed kamal disconnect fails the deploy" fail "connect app-food kamal-proxy
disconnect kamal app-food-1"
[ "$(nets_of app-food-1)" = "app-food kamal pair-family-food" ] || { echo "FAIL: unexpected networks after failed disconnect"; fail=1; }

reset
write_state '
s["containers"]["kamal-proxy"]["networks"]["open-webui"] = []
s["containers"]["gateway-1"]["networks"]["app-food"] = []
s["containers"]["postgres-postgres-1"]["networks"]["app-food"] = ["postgres"]
s["containers"]["pocket-id-1"]["networks"]["app-food"] = ["pocket-id"]
s["containers"]["app-food-1"]["networks"] = {"app-food": ["food"], "pair-family-food": ["food"], "kamal": ["food"]}
'
SERVICE=tools-xdoubleu-com-food
NOOP_DISCONNECT_SUBSTR="disconnect kamal app-food-1" check "a kamal disconnect that did nothing fails the deploy" fail "connect app-food kamal-proxy
disconnect kamal app-food-1"

reset
write_state '
s["containers"].pop("gateway-1")
'
SERVICE=tools-xdoubleu-com-food
check "a missing gateway fails before food leaves kamal" fail "connect open-webui kamal-proxy"
[ "$(nets_of app-food-1)" = "app-food kamal" ] || { echo "FAIL: food moved without gateway"; fail=1; }

reset
write_state '
s["containers"].pop("pocket-id-1")
'
SERVICE=tools-xdoubleu-com-food
check "a missing pocket-id fails before food leaves kamal" fail "connect open-webui kamal-proxy
connect app-food gateway-1
connect --alias postgres app-food postgres-postgres-1"
[ "$(nets_of app-food-1)" = "app-food kamal" ] || { echo "FAIL: food moved without pocket-id"; fail=1; }

reset
write_state '
s["networks"].remove("pair-family-food")
'
SERVICE=tools-xdoubleu-com-food
check "a missing pair network is created before food joins it" ok "connect open-webui kamal-proxy
connect app-food gateway-1
connect --alias postgres app-food postgres-postgres-1
connect --alias pocket-id app-food pocket-id-1
connect app-food kamal-proxy
disconnect app-food app-food-1
connect --alias food app-food app-food-1
create pair-family-food
connect --alias food pair-family-food app-food-1
disconnect kamal app-food-1"

reset
FAIL_CONNECT_SUBSTR="open-webui kamal-proxy" SERVICE=open-webui check "a proxy that will not attach keeps Open WebUI on kamal" fail "connect open-webui kamal-proxy"
[ "$(nets_of open-webui-1)" = "kamal open-webui" ] || { echo "FAIL: Open WebUI moved without proxy"; fail=1; }

reset
write_state '
s["containers"].pop("postgres-postgres-1")
'
SERVICE=open-webui check "a missing Postgres fails before Open WebUI leaves kamal" fail "connect open-webui kamal-proxy"
[ "$(nets_of open-webui-1)" = "kamal open-webui" ] || { echo "FAIL: Open WebUI moved without Postgres"; fail=1; }

reset
SERVICE=some-other-service
check "an unknown service only checks kamal-proxy" ok "connect open-webui kamal-proxy"

# attach-proxy connects the rebuild proxy to Open WebUI and every app network.
reset
apps_list=$(jq -r '.apps[] | "connect app-\(.) kamal-proxy"' infra/config/app-networks.json)
PATH="$WORK/bin:$PATH" STATE="$STATE" KAMAL_HOSTS=192.0.2.1 KAMAL_SERVICE=   "$SCRIPT" attach-proxy deploy@192.0.2.1 > "$WORK/log" 2>&1 || fail=1
expected="connect open-webui kamal-proxy
$apps_list"
if [ "$(calls)" = "$expected" ]; then
  printf 'PASS: %s\n' "attach-proxy joins Open WebUI and every app network"
else
  printf 'FAIL: %s\n' "attach-proxy joins Open WebUI and every app network"
  echo "calls:"; calls >&2
  fail=1
fi

# pre-app-boot stops a running gateway before Kamal starts its replacement.
reset
SERVICE=gateway SUB=pre-app-boot
check "gateway pre-app-boot stops the old container" ok "stop gateway-1"
[ "$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["containers"]["gateway-1"].get("running"))' "$STATE")" = False ] ||
  { echo "FAIL: gateway still running"; fail=1; }

# Pocket ID is single-replica, so pre-app-boot stops the old one too.
reset
SERVICE=pocket-id SUB=pre-app-boot
check "pocket-id pre-app-boot stops the old container" ok "stop pocket-id-1"
[ "$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["containers"]["pocket-id-1"].get("running"))' "$STATE")" = False ] ||
  { echo "FAIL: old pocket-id still running"; fail=1; }

reset
SERVICE=tools-xdoubleu-com-food SUB=pre-app-boot
check "other services' pre-app-boot touches nothing" ok ""

exit "$fail"
