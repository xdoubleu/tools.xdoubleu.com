#!/usr/bin/env bash
# Exercises scripts/kamal/selfupdate_gateway.sh against a stubbed Docker daemon.
set -uo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
SCRIPT="$ROOT_DIR/scripts/kamal/selfupdate_gateway.sh"

fail=0
WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT
mkdir "$WORK/bin"

cat > "$WORK/bin/docker" <<'SH'
#!/usr/bin/env python3
import json, os, sys

path = os.environ["DOCKER_STATE"]
state = json.load(open(path))

def save():
    json.dump(state, open(path, "w"))

def health_status(c):
    image = c.get("image", "")
    if not c.get("running"):
        return "starting"
    if image.endswith(":broken"):
        return "unhealthy"
    if image.endswith(":breaks-after-swap"):
        if c.get("temp"):
            return "healthy"
        c["checks"] = c.get("checks", 0) + 1
        save()
        return "healthy" if c["checks"] <= 2 else "unhealthy"
    return "healthy"

def resolve(name):
    if name in state["containers"]:
        return name
    for key, c in state["containers"].items():
        if c["id"] == name:
            return key
    return name

args = sys.argv[1:]
cmd = args[0]
if cmd == "ps":
    for name, c in state["containers"].items():
        if c.get("running") and c.get("service") == "gateway":
            print(c["id"])
    sys.exit(0)
if cmd == "inspect":
    fmt = args[args.index("--format") + 1] if "--format" in args else ""
    name = args[-1]
    c = state["containers"].get(name) or next(
        (v for v in state["containers"].values() if v["id"] == name), None)
    if c is None:
        sys.exit(1)
    if fmt == "{{json .Config.Env}}":
        print(json.dumps(c["env"]))
    elif fmt == "{{json .NetworkSettings.Networks}}":
        print(json.dumps({n: {} for n in c["networks"]}))
    elif fmt == "{{.Name}}":
        print("/" + c["name"])
    elif fmt == "{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Running}}{{end}}":
        print(health_status(c))
    elif fmt == "{{.State.Running}}":
        print("true" if c.get("running") and health_status(c) == "healthy" else "false")
    else:
        sys.exit(2)
    sys.exit(0)
if cmd in ("image", "pull"):
    sys.exit(0)
if cmd == "create":
    name = args[args.index("--name") + 1]
    image = args[-1]
    publish = args[args.index("-p") + 1]
    env_file = args[args.index("--env-file") + 1]
    env = [line.rstrip("\n") for line in open(env_file) if line.strip()]
    state["containers"][name] = {
        "id": "id-" + name, "name": name, "image": image, "running": False,
        "service": "gateway", "networks": ["kamal"], "env": env,
        "temp": publish.startswith("127.0.0.1"),
    }
    save()
    sys.exit(0)
if cmd == "network":
    name, net = resolve(args[-1]), args[-2]
    state["containers"][name]["networks"].append(net)
    save()
    sys.exit(0)
if cmd == "start":
    name = resolve(args[-1])
    if not state["containers"][name].get("running"):
        state["containers"][name]["running"] = True
        save()
    sys.exit(0)
if cmd == "stop":
    name = resolve(args[-1])
    state["containers"][name]["running"] = False
    save()
    sys.exit(0)
if cmd == "rm":
    state["containers"].pop(resolve(args[-1]), None)
    save()
    sys.exit(0)
sys.exit(2)
SH
chmod +x "$WORK/bin/docker"

# check NAME IMAGE EXPECTATION: EXPECTATION is updated|refused|rolled-back.
check() {
  local name=$1 image=$2 want=$3 status
  : > "$WORK/state.json"
  python3 - "$WORK/state.json" <<'SH'
import json, sys
json.dump({"containers": {
    "gateway-web-old": {
        "id": "oldid", "name": "gateway-web-old", "service": "gateway",
        "image": "gateway:old", "running": True, "networks": ["kamal", "app-polls"],
        "env": ["KAMAL_VERSION=old", "KAMAL_CONTAINER_NAME=gateway-web-old",
                "ORIGIN_CERT_PEM=line1\nline2", "OIDC_COOKIE_SECRET=x"],
    },
}}, open(sys.argv[1], "w"))
SH
  status=ok
  PATH="$WORK/bin:$PATH" DOCKER_STATE="$WORK/state.json" HEALTH_TIMEOUT=2 GRACE_SECONDS=2 \
    "$SCRIPT" "$image" new > "$WORK/log" 2>&1 || status=fail
  if python3 - "$WORK/state.json" "$want" "$status" <<'SH'
import json, sys
state = json.load(open(sys.argv[1]))
want, status = sys.argv[2], sys.argv[3]
cs = state["containers"]
def running(n): return cs.get(n, {}).get("running")
def alive(n): return n in cs
if want == "updated":
    ok = status == "ok" and running("gateway-web-new") and not running("gateway-web-old") and "gateway-next" not in cs
    ok = ok and "kamal" in cs["gateway-web-new"]["networks"]
elif want == "refused":
    ok = status == "fail" and running("gateway-web-old") and not alive("gateway-web-new") and not alive("gateway-next")
elif want == "rolled-back":
    ok = status == "fail" and running("gateway-web-old") and not alive("gateway-web-new")
else:
    ok = False
sys.exit(0 if ok else 1)
SH
  then
    printf 'PASS: %s\n' "$name"
  else
    printf 'FAIL: %s (status %s)\n' "$name" "$status"
    cat "$WORK/log" >&2
    fail=1
  fi
}

check "healthy new image is swapped in" gateway:new updated
check "broken image is refused before the swap" gateway:broken refused
check "image that breaks after the swap is rolled back" gateway:breaks-after-swap rolled-back

# No running gateway: refuses without touching anything.
echo '{"containers":{}}' > "$WORK/state.json"
if PATH="$WORK/bin:$PATH" DOCKER_STATE="$WORK/state.json" "$SCRIPT" gateway:new new > "$WORK/log" 2>&1; then
  echo "FAIL: no running gateway"; fail=1
else
  echo "PASS: no running gateway is refused"
fi

exit "$fail"
