#!/usr/bin/env bash
# Works out the keys of the apps in infra/config/app-keys.json from one main key, $APPS_KEY,
# and exports them: <APP>_DB_PASSWORD, <APP>_GATEWAY_KEY, <APP>_CLIENT_SECRET,
# <APP>_FAMILY_KEY, with which the app asks Family who someone shares with,
# <APP>_CONNECTIONS_KEY, to ask Connections, <APP>_<NEED>_KEY for each app
# it needs in apps.json, and <APP>_HOOK_KEY for a deploy-time app hook. The same
# key comes out everywhere, so nothing has to store them. A higher number in
# app-keys.json replaces an app's keys.
# Never keys that encrypt stored data: those can't be replaced.
# Usage: source scripts/infra/app_keys.sh
# Its own names stay inside: whoever sources this may use the same ones.
export_app_keys() {
	local keys name value
	: "${APPS_KEY:?APPS_KEY is not set in GitHub}"
	keys=$(python3 - "$(dirname "${BASH_SOURCE[0]}")/../../infra/config/app-keys.json" "$(dirname "${BASH_SOURCE[0]}")/../../common/api/access/apps.json" <<'PY'
import hashlib, hmac, json, os, sys

main = os.environ["APPS_KEY"].encode()
if len(main) < 64:
    sys.exit("APPS_KEY is shorter than 64 characters")
apps = json.load(open(sys.argv[2]))
for app, version in json.load(open(sys.argv[1])).items():
    uses = ["DB_PASSWORD", "GATEWAY_KEY", "CLIENT_SECRET", "FAMILY_KEY", "CONNECTIONS_KEY", "TODOS_KEY", "BOOKS_KEY", "FEEDS_KEY", "HOOK_KEY"]
    for need in sorted(apps.get(app, {}).get("needs", [])):
        use = need.upper() + "_KEY"
        if use not in uses:
            uses.append(use)
    for use in uses:
        text = f"{app}/{use}/{version}".encode()
        print(f"{app.upper()}_{use}={hmac.new(main, text, hashlib.sha256).hexdigest()}")
PY
) || return 1
	while IFS='=' read -r name value; do
		# GitHub only hides the secrets it knows itself.
		[ -z "${GITHUB_ACTIONS:-}" ] || echo "::add-mask::$value"
		export "$name=$value"
	done <<<"$keys"
}
export_app_keys
