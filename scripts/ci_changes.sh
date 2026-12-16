#!/usr/bin/env bash
# Local mirror of the `changes` job in .github/workflows/main.yml: prints
# `<flag>=true|false` per line for the files changed vs the base (default
# origin/main, else main), committed, staged, unstaged or untracked.
# Keep the patterns in step with the paths-filter blocks there.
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

api=0; any '^api/' "$md" || api=1
web=0; any '^web/' "$md" || web=1
kobo=0; any '^kobo-gateway/' "$md" || kobo=1
runner=0; any '^factory-runner/' "$md" || runner=1
infra=0; any '^infra/' "$md" || infra=1
config_api=0; any '^config/deploy\.api\.yml$' '' || config_api=1
config_grafana=0; any '^config/deploy\.grafana\.yml$' '' || config_grafana=1
proto=0; any '^(proto/|api/buf\.gen\.yaml$|web/buf\.gen\.yaml$|api/Makefile$|web/package\.json$)' '' || proto=1
# flake.lock moves nixpkgs (Go and every tool), so it runs every job like a workflow edit.
workflows=0; any '^(\.github/workflows/|flake\.lock$)' '' || workflows=1
selfupdate=0; any '^selfupdate/' '' || selfupdate=1
flake=0; any '^(flake\.nix|flake\.lock)$' '' || flake=1
wardcase=0; any '^wardcase/' '' || wardcase=1
wardkeep=0; any '^wardkeep/' '' || wardkeep=1
grafana=0; any '^(infra/grafana\.Dockerfile|infra/grafana/|scripts/validate_grafana_dashboards\.py$|scripts/verify_grafana_image\.sh$)' '' || grafana=1

# Which jobs main.yml runs (workflow edits run every module job).
w() { [ "$workflows" = 0 ]; }
on() { local x; for x in "$@"; do [ "$x" = 0 ] && return 0; done; w; }
direct() { local x; for x in "$@"; do [ "$x" = 0 ] && return 0; done; return 1; }
yn() { if "$@"; then echo true; else echo false; fi; }

kobo_t() { on "$kobo" "$selfupdate"; }
runner_t() { on "$runner" "$selfupdate" "$wardcase"; }

echo "proto=$(yn on "$proto")"
echo "api=$(yn on "$api" "$wardkeep" "$wardcase" "$proto" "$config_api" "$config_grafana")"
echo "web=$(yn on "$web" "$proto")"
echo "kobo_gateway=$(yn kobo_t)"
echo "factory_runner=$(yn runner_t)"
echo "infra=$(yn on "$infra")"
echo "flake=$(yn on "$flake")"
echo "grafana=$(yn on "$grafana" "$config_grafana")"
# Anything baked into the api image (build-api and the macOS builds it bundles).
echo "deployable=$(yn direct "$api" "$web" "$proto" "$kobo" "$selfupdate" "$runner" "$wardcase" "$wardkeep" "$config_api" "$config_grafana")"
