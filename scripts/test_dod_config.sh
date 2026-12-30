#!/usr/bin/env bash
# Verify .agents/repo.json keeps the fast CI-first preflight for app/docs
# changes while promoting the full local gate for CI/tooling/build/infra paths.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
cfg="$root/.agents/repo.json"
jq -e '.dod.pushGate == "ci" and ((.dod.commands // []) | index("make ci") != null)' "$cfg" >/dev/null

mapfile -t globs < <(jq -r '.dod.fullLocalPaths[]?' "$cfg")
[ "${#globs[@]}" -gt 0 ] || { echo "FAIL: dod.fullLocalPaths is missing" >&2; exit 1; }
matches() {
	local file=$1 glob
	for glob in "${globs[@]}"; do
		# shellcheck disable=SC2254 # the configured pattern is a glob on purpose
		case "$file" in $glob) return 0 ;; esac
	done
	return 1
}

fail=0
for file in \
	.github/workflows/main.yml \
	.github/workflows/nested/ci.yml \
	.github/actions/server-vpn/action.yml \
	.github/actionlint.yaml \
	.github/codeql/codeql-config.yml \
	Makefile \
	mk/app.mk \
	apps/books/Makefile \
	scripts/ci.sh \
	scripts/test_ci_changes.sh \
	flake.nix \
	flake.lock \
	Dockerfile \
	docker-compose.yml \
	go.mod \
	go.sum \
	buf.yaml \
	buf.gen.yaml \
	.golangci.yml \
	.sqlfluff \
	infra/prometheus.yml \
	.kamal/secrets \
	config/deploy.api.yml \
	config/deploy.app.yml \
	config/app-keys.json \
	.agents/repo.json \
	.factory/gates \
	package.json \
	package-lock.json; do
	matches "$file" || { echo "FAIL: $file must match dod.fullLocalPaths" >&2; fail=1; }
done

for file in \
	apps/books/api/app.go \
	apps/books/web/routes/kobos.tsx \
	web/components/HomeClient.tsx \
	docs/README.md \
	README.md \
	AGENTS.md \
	apps/README.md; do
	if matches "$file"; then
		echo "FAIL: $file must stay on the fast preflight" >&2
		fail=1
	fi
done

[ "$fail" = 0 ] && echo "dod-config: ok"
exit "$fail"
