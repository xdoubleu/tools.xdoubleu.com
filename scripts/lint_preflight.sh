#!/usr/bin/env bash
# Lint the changed areas using the same selection as CI, without tests or builds.
# App work runs through apps/<app>/Makefile; shared work runs root Makefile targets.
# Usage: scripts/lint_preflight.sh [base-ref]   (default origin/main, else main)
set -euo pipefail

cd "$(git rev-parse --show-toplevel)"
base=${1:-origin/main}
git rev-parse --verify -q "$base" >/dev/null || base=main

flags=$(mktemp)
trap 'rm -f "$flags"' EXIT
scripts/ci_changes.sh "$base" >"$flags"

flag() { sed -n "s/^$1=//p" "$flags"; }
list() { sed -n "s/^$1=\[\\(.*\\)\]$/\\1/p" "$flags" | tr -d '"' | tr ',' ' '; }
run() {
	echo "==> $*"
	"$@"
}

run make lint/docs lint/script-modes
if [ "$(flag workflows)" = true ]; then
	run make lint/workflows
fi

if [ "$(flag shared_api)" = true ]; then
	run make lint/shared
else
	run make lint/repo
fi

api_apps=$(list api_apps)
if [ -n "$api_apps" ]; then
	read -r -a app_list <<<"$api_apps"
	for app in "${app_list[@]}"; do
		run make -C "apps/$app" lint/api
	done
fi

web_apps=$(list web_apps)
if [ "$(flag shared_web)" = true ] || [ -n "$web_apps" ]; then
	if [ ! -x node_modules/.bin/vitest ]; then
		run npm ci
	fi
	if [ "$(flag shared_web)" = true ]; then
		run npm run lint:shared -w web
	fi
	if [ -n "$web_apps" ]; then
		read -r -a web_app_list <<<"$web_apps"
		for app in "${web_app_list[@]}"; do
			run make -C "apps/$app" lint/web
		done
	fi
fi

if [ "$(flag books)" = true ] || [ "$(flag kobo_gateway)" = true ]; then
	run sh -c 'for d in kobo-gateway selfupdate; do (cd "$d" && golangci-lint run); done'
fi
if [ "$(flag wardcase)" = true ]; then
	run sh -c 'for d in wardcase selfupdate; do (cd "$d" && golangci-lint run); done'
fi
if [ "$(flag infra)" = true ] && command -v tofu >/dev/null 2>&1; then
	run make lint/infra
fi
if [ "$(flag pocket_id)" = true ] && command -v tofu >/dev/null 2>&1; then
	run make lint/pocket-id
fi
