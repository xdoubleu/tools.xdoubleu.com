#!/usr/bin/env bash
# The one path filter: main.yml's `changes` job and scripts/ci.sh both read it.
# Prints `<flag>=true|false` per line for the files changed vs the base (default
# origin/main, else main), committed, staged, unstaged or untracked.
# Usage: scripts/ci_changes.sh [base-ref]
set -uo pipefail

cd "$(git rev-parse --show-toplevel)"
base=${1:-origin/main}
git rev-parse --verify -q "$base" >/dev/null || base=main
files=$(
	{
		git diff --name-only "$(git merge-base "$base" HEAD)" 2>/dev/null
		git ls-files --others --exclude-standard
	} | sort -u
)

# any <regex> [<excluded-regex>]: a changed file matches and is not excluded.
any() {
	local hits
	hits=$(grep -E "$1" <<<"$files" || true)
	[ -n "$2" ] && hits=$(grep -vE "$2" <<<"$hits" || true)
	[ -n "$hits" ]
}
md='\.md$'

# The Go server at the repo root.
go_paths='^(apps/|cmd/|gen/|kit/|platform/|go\.(mod|sum)$|Dockerfile$|Makefile$|buf\.gen|\.sqlfluff$|scripts/(check_|ensure_service_database)|tools/.*\.go$)'
# Each app's web sits beside its Go code and belongs to the web checks.
app_web='^(apps/[a-z]+|platform)/web/'
api=0; any "$go_paths" "$md|$app_web" || api=1
web_paths="^web/|$app_web|^redocly\.yaml$|^apps/[a-z]+/api/openapi\.yaml$|^config/(pages\.json|deploy\.pages\.yml)$|^(package(-lock)?\.json|eslint\.config\.mjs|prettier\.config\.cjs|knip\.config\.ts)$"
# This list of components is generated from web/, and web-lint compares it.
web=0; any "$web_paths" "$md" || any '^web/components/ui/README\.md$' '' || web=1
kobo=0; any '^kobo-gateway/' "$md" || kobo=1
runner=0; any '^factory-runner/' "$md" || runner=1
infra=0; any '^infra/' "$md" || infra=1
cloudflare=0; any '^cloudflare/' "$md" || cloudflare=1
pocket_id=0; any '^(pocket-id/|platform/api/access/apps\.json$|apps/[a-z]+/web/icon\.svg$)' "$md" || pocket_id=1
services=0; any '^(services/|platform/api/service/|cmd/polls/|config/deploy\.(pocket-id|open-webui|gateway|polls)\.yml$|infra/postgres-compose\.yml$)' "$md" || services=1
config_api=0; any '^config/deploy\.api\.yml$' '' || config_api=1
# Apps with a program and a deploy config of their own (cmd/<app>, config/deploy.<app>.yml).
# Each is built and deployed for its own files and for what every such app shares.
own_apps=() changed_apps=() own_paths=''
shared='^(kit/api/|platform/(api|web)/|web/(components|hooks|lib|public|app/globals\.css)|go\.(mod|sum)$|package(-lock)?\.json$|config/pages\.json$|\.kamal/)'
for main in cmd/*/main.go; do
	app=$(basename "$(dirname "$main")")
	[ "$app" != api ] && [ -f "config/deploy.$app.yml" ] || continue
	own_apps+=("\"$app\"") own_paths+="|^(apps|cmd)/$app/"
	any "$shared|^(apps|cmd)/$app/|^config/deploy\.$app\.yml$" "$md|_test\.go$|\.test\.tsx?$" && changed_apps+=("\"$app\"")
done
# The old server has none of those apps, nor the page server they run.
old=0; any "$go_paths|$web_paths" "$md|^platform/web/$own_paths" || old=1
proto=0; any '^((apps/[a-z]+|platform)/proto/|buf\.yaml$|buf\.gen\.yaml$|web/buf\.gen\.yaml$|Makefile$|web/package\.json$)' '' || proto=1
# flake.lock moves nixpkgs (Go and every tool), so it runs every job like a workflow edit.
workflows=0; any '^(\.github/workflows/|flake\.lock$)' '' || workflows=1
selfupdate=0; any '^selfupdate/' '' || selfupdate=1
flake=0; any '^(flake\.nix|flake\.lock)$' '' || flake=1
wardcase=0; any '^wardcase/' '' || wardcase=1

# Which checks run (workflow edits run every module job).
w() { [ "$workflows" = 0 ]; }
on() { local x; for x in "$@"; do [ "$x" = 0 ] && return 0; done; w; }
direct() { local x; for x in "$@"; do [ "$x" = 0 ] && return 0; done; return 1; }
yn() { if "$@"; then echo true; else echo false; fi; }

kobo_t() { on "$kobo" "$selfupdate"; }
runner_t() { on "$runner" "$selfupdate" "$wardcase"; }

echo "proto=$(yn on "$proto")"
echo "api=$(yn on "$api" "$proto" "$config_api")"
echo "web=$(yn on "$web" "$proto")"
echo "kobo_gateway=$(yn kobo_t)"
echo "factory_runner=$(yn runner_t)"
echo "infra=$(yn on "$infra")"
# Never on a workflow edit: it applies to the live Pocket ID.
echo "pocket_id=$(yn direct "$pocket_id")"
# Never on a workflow edit: it changes only with its own files.
echo "cloudflare=$(yn direct "$cloudflare")"
echo "services=$(yn direct "$services")"
echo "flake=$(yn on "$flake")"
# Anything baked into the api image (build-api and the macOS builds it bundles).
# A workflow edit rebuilds the image; a flake.lock bump alone does not.
edited=0; any '^\.github/workflows/' '' || edited=1
echo "deployable=$(yn direct "$old" "$proto" "$kobo" "$selfupdate" "$runner" "$wardcase" "$config_api" "$edited")"
list() { local IFS=,; echo "[$*]"; }
echo "all_apps=$(list ${own_apps[@]+"${own_apps[@]}"})"
# A workflow edit rebuilds them too.
if [ "$edited" = 0 ]; then changed_apps=(${own_apps[@]+"${own_apps[@]}"}); fi
echo "app_images=$(yn [ ${#changed_apps[@]} -gt 0 ])"
echo "apps=$(list ${changed_apps[@]+"${changed_apps[@]}"})"
echo "config_api=$(yn direct "$config_api")"
echo "workflows=$(yn w)"
