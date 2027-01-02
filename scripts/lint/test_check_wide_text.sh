#!/usr/bin/env bash
# Exercises check_wide_text.sh against a synthetic api/ tree.
set -uo pipefail

SCRIPT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/check_wide_text.sh"
fail_count=0
pass() { printf 'PASS: %s\n' "$1"; }
fail() { printf 'FAIL: %s\n%s\n' "$1" "$2"; fail_count=$((fail_count + 1)); }

WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT
api="$WORK/api"
mkdir -p "$api/apps/demo" "$api/internal" "$api/cmd" "$api/scripts/lint"
cp "$SCRIPT" "$api/scripts/lint/"
run() { "$api/scripts/lint/check_wide_text.sh" 2>&1; }

cat > "$api/apps/demo/ok.go" <<'GO'
package demo

const list = `SELECT id, content_html <> '' FROM t`

// wide-text: single-row
const full = `id, content_html`

func get() {
	// wide-text: single-row
	q := `SELECT ` + full + ` FROM t WHERE id = $1`
	_ = q
}
GO
out=$(run) && pass "has-content and marked reads pass" || fail "clean tree rejected" "$out"

printf 'package demo\nconst q = `SELECT content_html FROM t`\n' > "$api/apps/demo/bad.go"
out=$(run) && fail "bare read" "expected failure" \
  || { grep -q 'bad.go:2' <<<"$out" && pass "bare read is rejected" || fail "bare read" "$out"; }
rm "$api/apps/demo/bad.go"

printf 'package demo\nconst q = `SELECT ` + full + ` FROM t`\n' > "$api/apps/demo/leak.go"
out=$(run) && fail "unmarked use of marked const" "expected failure" \
  || { grep -q 'leak.go:2' <<<"$out" && pass "unmarked use of a marked const is rejected" || fail "marked const" "$out"; }

exit $((fail_count > 0))
