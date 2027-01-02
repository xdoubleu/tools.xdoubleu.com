#!/usr/bin/env bash
# The one path filter: main.yml's `changes` job and scripts/ci/ci.sh both read it.
# Prints `<flag>=true|false` per line for the files changed vs the base (default
# origin/main, else main), committed, staged, unstaged or untracked.
# Usage: scripts/ci/ci_changes.sh [base-ref]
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

# The Go code at the repo root.
go_paths='^(apps/|common/api/|services/|common/mk/|go\.(mod|sum)$|Makefile$|\.sqlfluff$|scripts/(lint/|infra/ensure_service_database\.sh$)|scripts/.*\.go$)'
# Each app's web sits beside its Go code and belongs to the web checks.
app_web='^(apps/[a-z]+/web/|common/web/)'
# Web tooling and custom ESLint rules live under scripts/ too.
web_scripts='^scripts/(web/|dev/(mobile_audit\.mjs|web_apps\.sh)$|images/generate_icons\.mjs$|lint/eslint-rules/)'
api=0; any "$go_paths" "$md|$app_web|$web_scripts" || api=1
web_paths="$app_web|$web_scripts|^redocly\.yaml$|^apps/[a-z]+/api/openapi\.yaml$|^(package(-lock)?\.json|eslint\.config\.mjs|prettier\.config\.cjs|knip\.config\.ts)$"
# This list of components is generated from common/web/ui, and web-lint compares it.
web=0; any "$web_paths" "$md" || any '^common/web/ui/components/ui/README\.md$' '' || web=1
infra=0; any '^infra/' "$md|^infra/(cloudflare|pocket-id|services)/" || infra=1
cloudflare=0; any '^infra/cloudflare/' "$md" || cloudflare=1
migrations=0; any '(^|/)migrations/.*\.sql$' '' || migrations=1
pocket_id=0; any '^(infra/pocket-id/|infra/config/app-keys\.json$|common/api/access/(apps|mcp)\.json$|apps/[a-z]+/web/icon\.svg$)' "$md" || pocket_id=1
services=0; any '^(infra/services/|infra/runtime/|infra/runtime-setup\.sh$|scripts/kamal/deploy_runtime\.sh$|infra/config/app-keys\.json$|scripts/infra/(app_keys\.sh|services_test\.sh)$|common/api/(service/|mcp/|access/mcp\.|clients/pocketidapi/)|services/pocket-id-proxy/|apps/polls/api/cmd/|infra/config/deploy\.(open-webui|app)\.yml$|infra/postgres-compose\.yml$|scripts/lint/gateway/)' "$md" || services=1
# Apps with a program of their own (apps/<app>/api/cmd) that the gateway sends visitors to.
# Each is built and deployed for its own files and for what every such app shares.
# One that is still being written has a program but no address: nothing to deploy.
own_apps=() changed_apps=() own_paths=''
shared='^(common/api/|services/|common/web/|common/mk/|go\.(mod|sum)$|package(-lock)?\.json$|infra/config/(app-keys\.json|deploy\.app\.yml)$|\.kamal/)'
for main in apps/*/api/cmd/main.go; do
	app=$(printf '%s\n' "$main" | cut -d/ -f2)
	[ -d "apps/$app" ] || continue
	own_paths+="|^apps/$app/"
	grep -qs -- "- name: $app\$" infra/services/gateway/config.yaml || continue
	own_apps+=("\"$app\"")
	if any "$shared|^apps/$app/" "$md|_test\.go$|\.test\.tsx?$"; then
		changed_apps+=("\"$app\"")
	fi
done
# Apps whose own checks run (ci-app.yml): changed themselves, using a changed
# app, or built on changed shared code.
api_shared='^(common/api/|services/|common/mk/|go\.(mod|sum)$|Makefile$|\.sqlfluff$|\.golangci\.yml$)'
web_shared='^(common/web/|redocly\.yaml$|(package(-lock)?\.json|eslint\.config\.mjs|prettier\.config\.cjs)$)|^scripts/(web/|dev/(mobile_audit\.mjs|web_apps\.sh)$|images/generate_icons\.mjs$|lint/eslint-rules/)'
api_apps=() web_apps=() all_api=() all_web=()
uses() { grep -rqE "$1" "apps/$2" --include='*.go' --include='*.ts' --include='*.tsx' --exclude-dir=node_modules; }
for dir in apps/*/; do
	app=$(basename "$dir")
	hit=1; any "^apps/$app/" "$md" && hit=0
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
		if [ $hit = 0 ] || any "$web_shared" "$md|^(common/web/ui/__tests__|common/web/server/tests)/"; then web_apps+=("\"$app\""); fi
	fi
done
# The tests of the shared code; an app with a program of its own touches neither.
api_rest=0; any "$go_paths" "$md|$app_web$own_paths" || api_rest=1
web_rest=0; any "$web_paths" "$md$own_paths" || web_rest=1
# Workflow edits only need the workflow lint; they neither deploy nor force every check.
workflows=0; any '^\.github/(workflows|actions)/' '' || workflows=1
flake=0; any '^(flake\.nix|flake\.lock)$' '' || flake=1
# flake.lock moves nixpkgs (Go and every tool), so it still runs every module job.
nixpkgs=0; any '^flake\.lock$' '' || nixpkgs=1

# Which checks run (a flake.lock bump runs every module job).
w() { [ "$nixpkgs" = 0 ]; }
on() { local x; for x in "$@"; do [ "$x" = 0 ] && return 0; done; w; }
direct() { local x; for x in "$@"; do [ "$x" = 0 ] && return 0; done; return 1; }
yn() { if "$@"; then echo true; else echo false; fi; }


echo "api=$(yn on "$api")"
echo "web=$(yn on "$web")"
echo "infra=$(yn on "$infra")"
# Never on a workflow edit: it applies to the live Pocket ID.
echo "pocket_id=$(yn direct "$pocket_id")"
# Never on a workflow edit: it changes only with its own files.
echo "cloudflare=$(yn direct "$cloudflare")"
echo "migrations=$(yn direct "$migrations")"
echo "services=$(yn direct "$services")"
echo "flake=$(yn on "$flake")"
list() { local IFS=,; echo "[$*]"; }
# A flake.lock bump runs every app's checks; workflow edits do not.
if [ "$nixpkgs" = 0 ]; then
	api_apps=(${all_api[@]+"${all_api[@]}"}) web_apps=(${all_web[@]+"${all_web[@]}"})
fi
echo "app_api=$(yn [ ${#api_apps[@]} -gt 0 ])"
echo "app_web=$(yn [ ${#web_apps[@]} -gt 0 ])"
echo "api_apps=$(list ${api_apps[@]+"${api_apps[@]}"})"
echo "web_apps=$(list ${web_apps[@]+"${web_apps[@]}"})"
echo "shared_api=$(yn on "$api_rest")"
echo "shared_web=$(yn on "$web_rest")"
check_apps=$(printf '%s\n' ${api_apps[@]+"${api_apps[@]}"} ${web_apps[@]+"${web_apps[@]}"} | sort -u | paste -sd, -)
echo "check_apps=[$check_apps]"
book_app=true
printf '%s\n' ${api_apps[@]+"${api_apps[@]}"} ${web_apps[@]+"${web_apps[@]}"} | grep -qxF '"books"' || book_app=false
echo "books=$book_app"
echo "all_api_apps=$(list ${all_api[@]+"${all_api[@]}"})"
echo "all_web_apps=$(list ${all_web[@]+"${all_web[@]}"})"
echo "all_check_apps=[$(printf '%s\n' ${all_api[@]+"${all_api[@]}"} ${all_web[@]+"${all_web[@]}"} | sort -u | paste -sd, -)]"
echo "all_apps=$(list ${own_apps[@]+"${own_apps[@]}"})"
echo "app_images=$(yn [ ${#changed_apps[@]} -gt 0 ])"
echo "apps=$(list ${changed_apps[@]+"${changed_apps[@]}"})"
echo "workflows=$(yn direct "$workflows")"
# Only Markdown or files under docs/: no code to lint, test or scan.
docs_only=0
{ [ -n "$files" ] && ! any '' "($md|^docs/)"; } || docs_only=1
echo "docs_only=$(yn direct "$docs_only")"
