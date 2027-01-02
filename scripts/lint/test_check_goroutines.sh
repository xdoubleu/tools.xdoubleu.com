#!/usr/bin/env bash
# Exercises check_goroutines.sh against a synthetic api/ tree.
set -uo pipefail

SCRIPT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/check_goroutines.sh"
fail_count=0
pass() { printf 'PASS: %s\n' "$1"; }
fail() { printf 'FAIL: %s\n%s\n' "$1" "$2"; fail_count=$((fail_count + 1)); }

WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT
api="$WORK/api"
mkdir -p "$api/apps/demo" "$api/scripts/lint"
cp "$SCRIPT" "$api/scripts/lint/"

printf 'package demo\nfunc a() {\n\t// goroutine: wg.Wait waits\n\tgo work()\n}\n' > "$api/apps/demo/ok.go"
printf 'package demo\nfunc t() {\n\tgo work()\n}\n' > "$api/apps/demo/ok_test.go"
out=$("$api/scripts/lint/check_goroutines.sh" 2>&1) \
  && pass "marked and test goroutines pass" || fail "clean tree rejected" "$out"

printf 'package demo\nfunc b() {\n\tgo func() {}()\n}\n' > "$api/apps/demo/bad.go"
out=$("$api/scripts/lint/check_goroutines.sh" 2>&1) \
  && fail "bare go statement" "expected failure" \
  || { grep -q 'bad.go:3' <<<"$out" && pass "bare go statement is rejected" || fail "bare go statement" "$out"; }

exit $((fail_count > 0))
