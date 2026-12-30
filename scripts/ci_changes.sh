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
selfupdate=0; any '^selfupdate/' '' || selfupdate=1
infra=0; any '^infra/' "$md|^infra/(cloudflare|pocket-id|services)/" || infra=1
cloudflare=0; any '^infra/cloudflare/' "$md" || cloudflare=1
migrations=0; any '(^|/)migrations/.*\.sql$' '' || migrations=1
pocket_id=0; any '^(infra/pocket-id/|config/app-keys\.json$|platform/api/access/(apps|mcp)\.json$|apps/[a-z]+/web/icon\.svg$)' "$md" || pocket_id=1
services=0; any '^(infra/services/|config/app-keys\.json$|scripts/app_keys\.sh$|platform/api/(service/|mcp/|access/mcp\.)|cmd/polls/|config/deploy\.(pocket-id|open-webui|gateway|app)\.yml$|infra/postgres-compose\.yml$)' "$md" || services=1
# The old server signs in to Todos' database too, until Todos' tools leave it.
config_api=0; any '^config/(deploy\.api\.yml|app-keys\.json)$' '' || config_api=1
# Apps with a program of their own (cmd/<app>) that the gateway sends visitors to.
# Each is built and deployed for its own files and for what every such app shares.
# One that is still being written has a program but no address: nothing to deploy.
own_apps=() changed_apps=() own_paths=''
shared='^(kit/api/|platform/(api|web)/|web/(components|hooks|lib|public|app/globals\.css)|go\.(mod|sum)$|package(-lock)?\.json$|config/(pages\.json|app-keys\.json|deploy\.app\.yml)$|\.kamal/)'
for main in cmd/*/main.go; do
	app=$(basename "$(dirname "$main")")
	[ -d "apps/$app" ] || continue
	# The old server can still serve it too, until its code is taken out there.
	grep -rqs --include='*.go' "\"tools\.xdoubleu\.com/apps/$app/" cmd/api || own_paths+="|^(apps|cmd)/$app/"
	grep -qs -- "- name: $app\$" infra/services/gateway/config.yaml || continue
	own_apps+=("\"$app\"")
	if any "$shared|^(apps|cmd)/$app/" "$md|_test\.go$|\.test\.tsx?$"; then
		changed_apps+=("\"$app\"")
	elif [ "$app" = books ] && { [ "$kobo" = 0 ] || [ "$selfupdate" = 0 ]; }; then
		# The Books image ships the kobo-gateway helper built from both modules.
		changed_apps+=("\"$app\"")
	fi
done
# The old server doesn't have the page server, nor the apps that left it.
old=0; any "$go_paths|$web_paths" "$md|^platform/web/$own_paths" || old=1
proto=0; any '^((apps/[a-z]+|platform)/proto/|buf\.yaml$|buf\.gen\.yaml$|web/buf\.gen\.yaml$|Makefile$|web/package\.json$)' '' || proto=1
# Apps whose own checks run (ci-app.yml): changed themselves, using a changed
# app, or built on changed shared code.
api_shared='^(kit/|platform/(api|proto)/|gen/|apps/[a-z]+/proto/|go\.(mod|sum)$|Makefile$|\.sqlfluff$|\.golangci\.yml$)'
web_shared='^(web/|platform/web/|apps/[a-z]+/proto/|redocly\.yaml$|(package(-lock)?\.json|eslint\.config\.mjs|prettier\.config\.cjs)$)'
api_apps=() web_apps=() all_api=() all_web=()
uses() { grep -rqE "$1" "apps/$2" --include='*.go' --include='*.ts' --include='*.tsx' --exclude-dir=node_modules; }
for dir in apps/*/; do
	app=$(basename "$dir")
	hit=1; any "^(apps|cmd)/$app/" "$md" && hit=0
	if [ "$app" = books ] && { [ "$kobo" = 0 ] || [ "$selfupdate" = 0 ]; }; then hit=0; fi
	for other in apps/*/; do
		other=$(basename "$other")
		[ $hit = 1 ] && [ "$other" != "$app" ] && any "^apps/$other/" "$md|_test\.go$|\.test\.tsx?$" &&
			uses "\"tools\.xdoubleu\.com/apps/$other/|/$other/web/" "$app" && hit=0
	done
	if [ -d "apps/$app/api" ]; then
		all_api+=("\"$app\"")
		if [ $hit = 0 ] || any "$api_shared" "$md"; then api_apps+=("\"$app\""); fi
	fi
	if [ -d "apps/$app/web" ]; then
		all_web+=("\"$app\"")
		if [ $hit = 0 ] || any "$web_shared" "$md|^(web/__tests__|platform/web/tests)/"; then web_apps+=("\"$app\""); fi
	fi
done
# The tests of the shared code and the old server; an app with a program of its own touches neither.
api_rest=0; any "$go_paths" "$md|$app_web$own_paths" || api_rest=1
web_rest=0; any "$web_paths|^config/pages\.json$" "$md$own_paths" || web_rest=1
# flake.lock moves nixpkgs (Go and every tool), so it runs every job like a workflow edit.
workflows=0; any '^(\.github/(workflows|actions)/|flake\.lock$)' '' || workflows=1
flake=0; any '^(flake\.nix|flake\.lock)$' '' || flake=1
wardcase=0; any '^wardcase/' '' || wardcase=1

# Which checks run (workflow edits run every module job).
w() { [ "$workflows" = 0 ]; }
on() { local x; for x in "$@"; do [ "$x" = 0 ] && return 0; done; w; }
direct() { local x; for x in "$@"; do [ "$x" = 0 ] && return 0; done; return 1; }
yn() { if "$@"; then echo true; else echo false; fi; }

kobo_t() { on "$kobo" "$selfupdate"; }
wardcase_t() { on "$wardcase" "$selfupdate"; }

echo "proto=$(yn on "$proto")"
echo "api=$(yn on "$api" "$proto" "$config_api")"
echo "web=$(yn on "$web" "$proto")"
echo "kobo_gateway=$(yn kobo_t)"
echo "wardcase=$(yn wardcase_t)"
echo "infra=$(yn on "$infra")"
# Never on a workflow edit: it applies to the live Pocket ID.
echo "pocket_id=$(yn direct "$pocket_id")"
# Never on a workflow edit: it changes only with its own files.
echo "cloudflare=$(yn direct "$cloudflare")"
echo "migrations=$(yn direct "$migrations")"
echo "services=$(yn direct "$services")"
echo "flake=$(yn on "$flake")"
# Anything baked into the api image (build-api and the macOS builds it bundles).
# A workflow edit rebuilds the image; a flake.lock bump alone does not.
edited=0; any '^\.github/(workflows|actions)/' '' || edited=1
deployable=$(yn direct "$old" "$proto" "$kobo" "$selfupdate" "$wardcase" "$config_api" "$edited")
echo "deployable=$deployable"
list() { local IFS=,; echo "[$*]"; }
# A workflow edit runs every app's checks.
if [ "$workflows" = 0 ]; then
	api_apps=(${all_api[@]+"${all_api[@]}"}) web_apps=(${all_web[@]+"${all_web[@]}"})
fi
echo "app_api=$(yn [ ${#api_apps[@]} -gt 0 ])"
echo "app_web=$(yn [ ${#web_apps[@]} -gt 0 ])"
echo "api_apps=$(list ${api_apps[@]+"${api_apps[@]}"})"
echo "web_apps=$(list ${web_apps[@]+"${web_apps[@]}"})"
echo "shared_api=$(yn on "$api_rest" "$proto" "$config_api")"
echo "shared_web=$(yn on "$web_rest" "$proto")"
check_apps=$(printf '%s\n' ${api_apps[@]+"${api_apps[@]}"} ${web_apps[@]+"${web_apps[@]}"} | sort -u | paste -sd, -)
echo "check_apps=[$check_apps]"
book_app=true
printf '%s\n' ${api_apps[@]+"${api_apps[@]}"} ${web_apps[@]+"${web_apps[@]}"} | grep -qxF '"books"' || book_app=false
echo "books=$book_app"
echo "all_api_apps=$(list ${all_api[@]+"${all_api[@]}"})"
echo "all_web_apps=$(list ${all_web[@]+"${all_web[@]}"})"
echo "all_check_apps=[$(printf '%s\n' ${all_api[@]+"${all_api[@]}"} ${all_web[@]+"${all_web[@]}"} | sort -u | paste -sd, -)]"
echo "all_apps=$(list ${own_apps[@]+"${own_apps[@]}"})"
# A workflow edit rebuilds them too.
if [ "$edited" = 0 ]; then changed_apps=(${own_apps[@]+"${own_apps[@]}"}); fi
echo "app_images=$(yn [ ${#changed_apps[@]} -gt 0 ])"
echo "apps=$(list ${changed_apps[@]+"${changed_apps[@]}"})"
kobo_build=false
printf '%s\n' ${changed_apps[@]+"${changed_apps[@]}"} | grep -qxF '"books"' && kobo_build=true
echo "kobo_build=$kobo_build"
echo "config_api=$(yn direct "$config_api")"
echo "workflows=$(yn w)"
