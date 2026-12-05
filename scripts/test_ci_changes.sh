#!/usr/bin/env bash
# Exercises scripts/ci_changes.sh and the dry-run plan of scripts/ci.sh in a synthetic repo.
set -euo pipefail

src=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cd "$tmp"
git init -q -b main .
git config user.email t@t && git config user.name t
mkdir -p scripts && cp "$src/ci_changes.sh" "$src/ci.sh" scripts/
git add . && git commit -qm base
git switch -qc topic

fail() { echo "FAIL: $*" >&2; exit 1; }
flag() { scripts/ci_changes.sh main | grep -x "$1" >/dev/null || fail "expected $1"; }

mkdir web && echo x >web/a.ts && echo x >web/README.md
flag web=true; flag api=false; flag deployable=true; flag kobo_gateway=false

git add . && git commit -qm web
rm -rf web/a.ts; git rm -q -r web
mkdir -p api && echo x >api/README.md
flag api=false; flag deployable=false

mkdir -p .github/workflows && echo x >.github/workflows/x.yml
flag api=true; flag web=true; flag flake=true; flag deployable=false

echo x >selfupdate.txt; mkdir selfupdate && echo x >selfupdate/a.go
flag kobo_gateway=true; flag factory_runner=true; flag deployable=true

echo x >wardkeep.txt; mkdir wardkeep && echo x >wardkeep/a.go
flag api=true; flag deployable=true

out=$(CI_DRY=1 CI_REPORT="$tmp/r.json" scripts/ci.sh main)
grep -q 'repo-checks: lint/docs' <<<"$out" || fail "plan lacks repo-checks"
grep -q '"ok":true' "$tmp/r.json" || fail "report not ok"
echo "ci_changes ok"
