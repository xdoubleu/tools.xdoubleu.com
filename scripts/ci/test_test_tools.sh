#!/usr/bin/env bash
# Tests the deterministic test overview and duplicate-coverage audit scripts on
# a small synthetic repo: same commit + inputs must give identical output.
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cd "$tmp"
git init -q -b main .
git config user.email t@t && git config user.name t

mkdir -p apps/x/api/internal/services apps/x/api internal
cat >apps/x/api/internal/services/votes.go <<'EOF'
package services

func CreateVote(name string) string { return name }

func helper() {}
EOF
cat >apps/x/api/internal/services/votes_internal_test.go <<'EOF'
package services

import "testing"

func TestCreateVote(t *testing.T) {
	if CreateVote("a") != "a" {
		t.Fatal("bad")
	}
}
EOF
cat >apps/x/api/votes_test.go <<'EOF'
package x_test

import (
	"testing"

	"tools.xdoubleu.com/apps/x/api/internal/services"
)

func TestVoteFlow(t *testing.T) {
	if services.CreateVote("a") != "a" {
		t.Fatal("bad")
	}
}
EOF
cat >apps/x/api/openapi.yaml <<'EOF'
openapi: 3.0.0
EOF
git add . && git commit -qm base

python3 "$root/scripts/test_overview.py" --root "$tmp" --out "$tmp/overview-1" >/dev/null
python3 "$root/scripts/test_overview.py" --root "$tmp" --out "$tmp/overview-2" >/dev/null
cmp "$tmp/overview-1/test-data.json" "$tmp/overview-2/test-data.json"
cmp "$tmp/overview-1/test-pyramid.html" "$tmp/overview-2/test-pyramid.html"

python3 "$root/scripts/test_coverage_audit.py" static --root "$tmp" --out "$tmp/static-1.json" >/dev/null
python3 "$root/scripts/test_coverage_audit.py" static --root "$tmp" --out "$tmp/static-2.json" >/dev/null
cmp "$tmp/static-1.json" "$tmp/static-2.json"

python3 - "$tmp/static-1.json" <<'PY'
import json, sys
data = json.load(open(sys.argv[1]))
assert data["meta"]["schemaVersion"] == 1
assert data["meta"]["contentHash"]
assert data["summary"]["goTestFilesByKind"] == {"integration": 1, "unit": 1}, data["summary"]
symbols = [c["symbol"] for c in data["goCandidates"]]
assert "CreateVote" in symbols, symbols
PY

cat >"$tmp/unit.out" <<'EOF'
mode: set
tools.xdoubleu.com/apps/x/api/internal/services/votes.go:3.1,3.40 2 1
tools.xdoubleu.com/apps/x/api/internal/services/votes.go:5.1,5.20 1 1
EOF
cat >"$tmp/integration.out" <<'EOF'
mode: set
tools.xdoubleu.com/apps/x/api/internal/services/votes.go:3.1,3.40 2 1
tools.xdoubleu.com/apps/x/api/internal/services/votes.go:5.1,5.20 1 0
EOF
python3 "$root/scripts/test_coverage_audit.py" profiles --root "$tmp" \
	--unit "$tmp/unit.out" --integration "$tmp/integration.out" --out "$tmp/profiles-1.json" >/dev/null
python3 "$root/scripts/test_coverage_audit.py" profiles --root "$tmp" \
	--unit "$tmp/unit.out" --integration "$tmp/integration.out" --out "$tmp/profiles-2.json" >/dev/null
cmp "$tmp/profiles-1.json" "$tmp/profiles-2.json"
python3 - "$tmp/profiles-1.json" <<'PY'
import json, sys
data = json.load(open(sys.argv[1]))
assert data["totals"]["overlap"] == 2, data["totals"]
assert data["duplicates"][0]["file"] == "apps/x/api/internal/services/votes.go"
PY

cat >"$tmp/unit.info" <<'EOF'
SF:apps/x/web/a.ts
DA:1,1
DA:2,1
DA:3,0
end_of_record
EOF
cat >"$tmp/integration.info" <<'EOF'
SF:apps/x/web/a.ts
DA:1,2
DA:2,0
DA:3,1
end_of_record
EOF
python3 "$root/scripts/test_coverage_audit.py" profiles --root "$tmp" \
	--unit "$tmp/unit.info" --integration "$tmp/integration.info" --out "$tmp/lcov-1.json" >/dev/null
python3 "$root/scripts/test_coverage_audit.py" profiles --root "$tmp" \
	--unit "$tmp/unit.info" --integration "$tmp/integration.info" --out "$tmp/lcov-2.json" >/dev/null
cmp "$tmp/lcov-1.json" "$tmp/lcov-2.json"
python3 - "$tmp/lcov-1.json" <<'PY'
import json, sys
data = json.load(open(sys.argv[1]))
assert data["totals"]["overlap"] == 1, data["totals"]
assert data["duplicates"][0]["overlappingLines"] == [[1, 1]]
PY

# web_apps.sh test <app> runs only that app's page-server tests.
web="$tmp/web"
mkdir -p "$web/scripts/dev" "$web/scripts/ci" "$web/common/web/ui" \
	"$web/common/web/server/tests" "$web/apps/a/web" "$web/apps/b/web" "$tmp/bin"
cp "$root/scripts/dev/web_apps.sh" "$web/scripts/dev/web_apps.sh"
printf 'no pages here\n' >"$web/common/web/server/tests/00-helper.test.ts"
printf 'pagesOf(%s)\n' "'a'" >"$web/common/web/server/tests/a.test.ts"
printf 'pagesOf(%s)\n' "'b'" >"$web/common/web/server/tests/b.test.ts"
printf 'shared\n' >"$web/common/web/server/tests/shared.test.ts"
cat >"$tmp/bin/npx" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >"$NPX_LOG"
EOF
chmod +x "$tmp/bin/npx"
printf '#!/usr/bin/env bash\nexit 0\n' >"$web/scripts/ci/diff_coverage.sh"
chmod +x "$web/scripts/ci/diff_coverage.sh"
PATH="$tmp/bin:$PATH" NPX_LOG="$tmp/npx-a.log" "$web/scripts/dev/web_apps.sh" test a
grep -F '../server/tests/a.test.ts' "$tmp/npx-a.log" >/dev/null
! grep -E '00-helper\.test\.ts|b\.test\.ts|shared\.test\.ts' "$tmp/npx-a.log"
PATH="$tmp/bin:$PATH" NPX_LOG="$tmp/npx-b.log" "$web/scripts/dev/web_apps.sh" test b
grep -F '../server/tests/b.test.ts' "$tmp/npx-b.log" >/dev/null
! grep -E '00-helper\.test\.ts|a\.test\.ts|shared\.test\.ts' "$tmp/npx-b.log"
PATH="$tmp/bin:$PATH" NPX_LOG="$tmp/npx-shared.log" "$web/scripts/dev/web_apps.sh" test-shared
grep -F '../server/tests/' "$tmp/npx-shared.log" >/dev/null
