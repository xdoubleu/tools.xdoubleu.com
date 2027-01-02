#!/usr/bin/env bash
# Exercises scripts/ci/ci_changes.sh and the dry-run plan of scripts/ci/ci.sh in a synthetic repo.
set -euo pipefail
# The caller may itself be a ci.sh run; its settings must not leak in.
unset CI_APPS CI_ONLY CI_ALL CI_DRY CI_REPORT CI_JOBS TEST_DB_RUN COVERAGE

src=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cd "$tmp"
git init -q -b main .
git config user.email t@t && git config user.name t
mkdir -p scripts/ci && cp "$src/ci_changes.sh" "$src/ci.sh" scripts/ci/
git add . && git commit -qm base
git switch -qc topic

fail() { echo "FAIL: $*" >&2; exit 1; }
flag() { scripts/ci/ci_changes.sh main | grep -xF "$1" >/dev/null || fail "expected $1"; }

mkdir -p common/web/ui && echo x >common/web/ui/a.ts && echo x >common/web/ui/README.md
flag web=true; flag api=false

git add . && git commit -qm web
rm -rf common/web/ui/a.ts; git rm -q -r common/web/ui
mkdir -p apps && echo x >apps/README.md
flag api=false

# The generated component list is Markdown that web-lint checks.
mkdir -p common/web/ui/components/ui && echo x >common/web/ui/components/ui/README.md
flag web=true; flag api=false
rm -r common/web

# An app's web folder is web, not the Go server.
mkdir -p apps/x/web && echo x >apps/x/web/a.ts
flag web=true; flag api=false
rm -r apps/x
mkdir -p common/web/server && echo x >common/web/server/a.ts
flag web=true; flag api=false
rm -r common/web

# The shared Go code counts like an app's own.
for f in common/api/a.go common/api/kit/a.go; do
	mkdir -p "$(dirname "$f")" && echo x >"$f"
	flag api=true
	rm -r "${f%%/*}"
done

# An app's route config is part of its web folder.
mkdir -p apps/x/web && echo x >apps/x/web/routes.ts
flag web=true; flag api=false
rm -r apps/x

# Web tooling and custom lint rules in scripts/ are web changes, not Go changes.
for f in scripts/web/generate_ui_catalog.mjs scripts/images/generate_icons.mjs scripts/dev/mobile_audit.mjs scripts/dev/web_apps.sh scripts/lint/eslint-rules/no-tolocale.mjs; do
	mkdir -p "$(dirname "$f")" && echo x >"$f"
	flag web=true; flag api=false
	rm -rf scripts/web scripts/images scripts/dev scripts/lint
done

# Pocket ID follows the apps' group list, and never infra-apply, which can
# rebuild the server.
mkdir -p common/api/access && echo '{}' >common/api/access/apps.json
flag pocket_id=true; flag infra=false; flag api=true
rm -r common/api
mkdir -p infra/pocket-id && echo x >infra/pocket-id/main.tf
flag pocket_id=true; flag infra=false
rm -r infra/pocket-id

# A Cloudflare change must not run infra-apply, which can rebuild the server.
mkdir -p infra/cloudflare && echo x >infra/cloudflare/tunnel-setup.sh
flag cloudflare=true; flag infra=false; flag workflows=false
rm -r infra/cloudflare

# Migration files are their own change-enabled scope.
mkdir -p apps/books/api/migrations && echo x >apps/books/api/migrations/20261230000000_x.sql
flag migrations=true; flag workflows=false
rm -r apps/books

mkdir -p apps/polls/web && echo x >apps/polls/web/icon.svg
flag pocket_id=true; flag web=true
rm apps/polls/web/icon.svg

# An app with a program of its own is built and deployed for its own files.
mkdir -p apps/{polls,trains,todos,books}/api/cmd apps/{polls,trains,todos,books}/web infra/config infra/services/gateway
printf -- '- name: polls\n- name: trains\n' >infra/services/gateway/config.yaml
echo x | tee apps/{polls,trains,todos}/api/cmd/main.go apps/{polls,trains,todos,books}/README.md infra/config/deploy.{pocket-id,app}.yml >/dev/null
git add . && git commit -qm apps
on_base() { local out; out=$(scripts/ci/ci_changes.sh HEAD); grep -xF "$1" <<<"$out" >/dev/null || { printf '%s\n' "$out" >&2; fail "expected $1 for $f"; }; }
for f in apps/polls/api/a.go apps/polls/web/a.tsx apps/polls/api/cmd/main.go; do
	mkdir -p "$(dirname "$f")" && echo y >"$f"
	on_base 'apps=["polls"]'
	git clean -qfd && git checkout -q .
done
for f in apps/polls/api/a_test.go apps/books/api/a.go; do
	mkdir -p "$(dirname "$f")" && echo y >"$f"
	on_base 'apps=[]'
	git clean -qfd && git checkout -q .
done
# One that is being written: not deployed yet, and not shared code.
f=apps/todos/api/a.go; mkdir -p apps/todos/api && echo y >$f
on_base 'apps=[]'; on_base shared_api=false
git clean -qfd; rmdir apps/todos/api 2>/dev/null || true
f=common/api/a.go; mkdir -p common/api && echo y >$f
on_base 'apps=["polls","trains"]'
git clean -qfd
f=infra/config/app-keys.json; echo y >$f
on_base 'apps=["polls","trains"]'; on_base pocket_id=true; on_base services=true
git clean -qfd
f=infra/config/deploy.app.yml; echo y >$f
on_base 'apps=["polls","trains"]'
git checkout -q .

# Each app's own checks: for its own files, what it uses and the code they share.
mkdir -p apps/{polls,trains,books}/{api,web}
printf 'import "tools.xdoubleu.com/apps/books/api"\n' | tee apps/trains/api/uses.go >apps/polls/api/own.go
echo x | tee apps/polls/api/own.go apps/{polls,trains,books}/web/a.ts apps/books/api/a.go >/dev/null
git add . && git commit -qm checks
expect() { echo y >>"$f"; for want; do on_base "$want"; done; git clean -qfd && git checkout -q .; }
f=apps/polls/api/own.go
expect 'api_apps=["polls"]' 'web_apps=["polls"]' 'check_apps=["polls"]' shared_api=false shared_web=false api=true
f=apps/books/api/a.go
expect 'api_apps=["books","trains"]' shared_api=true
mkdir -p common/api common/web/server/tests common/web/ui/__tests__
f=common/api/a.go
expect 'api_apps=["books","polls","todos","trains"]' 'web_apps=[]' shared_api=true shared_web=false
mkdir -p common/web/ui/__tests__ common/web/ui/lib; f=common/web/ui/__tests__/a.test.ts
expect 'web_apps=[]' 'check_apps=[]' shared_web=true shared_api=false
mkdir -p common/web/ui/lib; f=common/web/ui/lib/a.ts
expect 'web_apps=["books","polls","trains"]' 'api_apps=[]' shared_web=true
f=README.md
expect 'check_apps=[]' shared_api=false shared_web=false docs_only=true
mkdir -p docs && echo x >docs/a.png
on_base docs_only=true
echo x >docs/a.ts
on_base docs_only=true
on_base api=false; on_base web=false
rm -r docs
f=apps/polls/api/a.go
on_base docs_only=false
git clean -qfd

mkdir -p .github/workflows && echo x >.github/workflows/x.yml
on_base cloudflare=false; on_base migrations=false
on_base api=false; on_base web=false; on_base flake=false; on_base workflows=true
on_base check_apps=[]; on_base shared_api=false; on_base shared_web=false; on_base app_images=false

rm -r .github; mkdir -p .github/actions/a && echo x >.github/actions/a/action.yml
on_base cloudflare=false; on_base workflows=true; on_base shared_api=false; on_base app_images=false
rm -r .github

echo '{}' >flake.lock
on_base flake=true; on_base workflows=false; on_base api=true; on_base web=true; on_base app_images=false
rm flake.lock

mkdir -p apps/books/kobo-gateway && echo x >apps/books/kobo-gateway/a.swift
flag pocket_id=false

out=$(CI_DRY=1 CI_REPORT="$tmp/r.json" scripts/ci/ci.sh main)
grep -q '"ok":true' "$tmp/r.json" || fail "report not ok"
# CI_ONLY runs what it names, even unchanged, and rejects an unknown name.
out=$(CI_DRY=1 CI_ONLY=web-lint CI_REPORT="$tmp/r.json" scripts/ci/ci.sh main) || true
grep -q ' web-lint' <<<"$out" || fail "CI_ONLY did not select web-lint"
CI_DRY=1 CI_ONLY=no-such-check CI_REPORT="$tmp/r.json" scripts/ci/ci.sh main >/dev/null && fail "unknown check accepted"

# Every check must be run by a workflow; image and macOS builds ship from their own.
workflows="$src/../../.github/workflows"
CI_DRY=1 CI_ALL=1 CI_REPORT="$tmp/r.json" scripts/ci/ci.sh main >/dev/null
while IFS= read -r name; do
	case $name in build-*) continue ;; esac
	grep -qrE "CI_ONLY.*(^|[=,' ])$name([,' ]|$)" "$workflows" || fail "no workflow runs $name"
done < <(grep -o '"name":"[^"]*"' "$tmp/r.json" | cut -d'"' -f4)

# Web setup runs once per ci.sh invocation for every selected web check.
mkdir -p "$tmp/bin"
printf '#!/usr/bin/env bash\nexit 0\n' >"$tmp/bin/go"
printf '#!/usr/bin/env bash\nprintf "%%s\\n" "$*" >>"$NPM_LOG"\n' >"$tmp/bin/npm"
mkdir -p scripts/dev scripts/ci
printf '#!/usr/bin/env bash\nexit 0\n' >scripts/dev/web_apps.sh
chmod +x "$tmp/bin/go" "$tmp/bin/npm" scripts/dev/web_apps.sh
export PATH="$tmp/bin:$PATH"
export NPM_LOG="$tmp/npm.log"
: >"$NPM_LOG"
out=$(CI_ONLY=web-lint,web-test CI_REPORT="$tmp/r.json" scripts/ci/ci.sh main)
grep -q '"name":"web-lint","status":"pass"' "$tmp/r.json" || fail "web-lint did not pass"
grep -q '"name":"web-test","status":"pass"' "$tmp/r.json" || fail "web-test did not pass"
[ "$(grep -c '^ci$' "$NPM_LOG")" = 1 ] || fail "npm ci did not run exactly once"
: >"$NPM_LOG"
CI_DRY=1 CI_ONLY=web-lint CI_REPORT="$tmp/r.json" scripts/ci/ci.sh main >/dev/null
[ ! -s "$NPM_LOG" ] || fail "dry run ran npm ci"

# Parallel DB checks run together with isolated TEST_DB_RUN and coverage paths.
printf '#!/usr/bin/env bash\nexit 0\n' >scripts/dev/sandbox_postgres.sh
chmod +x scripts/dev/sandbox_postgres.sh
mkdir -p apps/books
cat >apps/books/Makefile <<'EOF'
test/api:
	$(MAKE) -C ../.. test/cov/apps
EOF
cat >Makefile <<'EOF'
test/cov/apps:
	@printf 'apps %s %s\n' "$$TEST_DB_RUN" "$$COVERAGE" >> "$$LOGFILE"
	@if ! mkdir "$$SYNC/lock" 2>/dev/null; then touch "$$SYNC/overlap"; fi
	@if [ "$$MODE" = parallel ]; then touch "$$SYNC/apps"; i=0; while [ ! -f "$$SYNC/shared" ] && [ $$i -lt 30 ]; do sleep 0.1; i=$$((i+1)); done; [ -f "$$SYNC/shared" ]; else sleep 0.2; fi
	@rmdir "$$SYNC/lock" 2>/dev/null || true
test/cov/shared:
	@printf 'shared %s %s\n' "$$TEST_DB_RUN" "$$COVERAGE" >> "$$LOGFILE"
	@if ! mkdir "$$SYNC/lock" 2>/dev/null; then touch "$$SYNC/overlap"; fi
	@if [ "$$MODE" = parallel ]; then touch "$$SYNC/shared"; i=0; while [ ! -f "$$SYNC/apps" ] && [ $$i -lt 30 ]; do sleep 0.1; i=$$((i+1)); done; [ -f "$$SYNC/apps" ]; else sleep 0.2; fi
	@rmdir "$$SYNC/lock" 2>/dev/null || true
EOF
export LOGFILE="$tmp/db.log" SYNC="$tmp/sync" MODE=parallel TEST_DB_RUN=outer
mkdir -p "$SYNC"
: >"$LOGFILE"
out=$(CI_ONLY=app-api-test,api-test CI_APPS=books CI_JOBS=2 CI_REPORT="$tmp/r.json" scripts/ci/ci.sh main)
[ "$(grep -o '"name":"[^"]*"' "$tmp/r.json" | cut -d'"' -f4 | paste -sd, -)" = "app-api-test,api-test" ] ||
	fail "parallel checks changed report order"
grep -q '"name":"app-api-test","status":"pass"' "$tmp/r.json" || fail "app-api-test did not pass in parallel"
grep -q '"name":"api-test","status":"pass"' "$tmp/r.json" || fail "api-test did not pass in parallel"
[ -e "$SYNC/overlap" ] || fail "parallel DB checks did not overlap"
[ "$(wc -l <"$LOGFILE" | tr -d ' ')" = 2 ] || fail "expected two DB check runs"
[ "$(awk '{print $2}' "$LOGFILE" | sort -u | wc -l | tr -d ' ')" = 2 ] || fail "parallel DB checks shared TEST_DB_RUN"
[ "$(awk '{print $3}' "$LOGFILE" | sort -u | wc -l | tr -d ' ')" = 2 ] || fail "parallel DB checks shared COVERAGE"
awk '$3 !~ /^\// {exit 1}' "$LOGFILE" || fail "COVERAGE is not an absolute logdir path"
grep -q ' outer ' "$LOGFILE" && fail "parallel DB check inherited outer TEST_DB_RUN"
grep -q ' coverage.out' "$LOGFILE" && fail "parallel DB check used default coverage.out"
[ -z "$(ls coverage* 2>/dev/null)" ] || fail "coverage artifacts left in checkout"
rm -rf "$SYNC" "$LOGFILE" && mkdir -p "$SYNC" && : >"$LOGFILE"
export MODE=serial
out=$(CI_ONLY=app-api-test,api-test CI_APPS=books CI_JOBS=1 CI_REPORT="$tmp/r.json" scripts/ci/ci.sh main)
grep -q '"name":"app-api-test","status":"pass"' "$tmp/r.json" || fail "app-api-test did not pass with CI_JOBS=1"
grep -q '"name":"api-test","status":"pass"' "$tmp/r.json" || fail "api-test did not pass with CI_JOBS=1"
[ ! -e "$SYNC/overlap" ] || fail "CI_JOBS=1 ran DB checks concurrently"
[ "$(wc -l <"$LOGFILE" | tr -d ' ')" = 2 ] || fail "expected two serial DB check runs"
CI_DRY=1 CI_JOBS=0 CI_REPORT="$tmp/r.json" scripts/ci/ci.sh main >/dev/null 2>&1 && fail "CI_JOBS=0 accepted"
# The native Swift kobo-gateway lives under Books: changes there rebuild and
# deploy its image without touching other apps.
mkdir "$tmp/books"
(
	cd "$tmp/books"
	git init -q -b main .
	git config user.email t@t && git config user.name t
	mkdir -p scripts/ci scripts/dev apps/books/{api/cmd,web} infra/services/gateway
	cp "$src/ci_changes.sh" scripts/ci/
	echo x >apps/books/api/cmd/main.go && echo x >apps/books/api/a.go && echo x >apps/books/web/a.ts
	printf -- '- name: books\n' >infra/services/gateway/config.yaml
	git add . && git commit -qm base
	git switch -qc topic
	for f in apps/books/kobo-gateway/a.swift; do
		mkdir -p "$(dirname "$f")" && echo y >"$f"
		for want in 'apps=["books"]' 'check_apps=["books"]' 'api_apps=["books"]' 'web_apps=["books"]' app_images=true; do
			scripts/ci/ci_changes.sh main | grep -xF "$want" >/dev/null || {
				echo "FAIL: expected $want for $f" >&2
				scripts/ci/ci_changes.sh main >&2
				exit 1
			}
		done
		rm -r "${f%%/*}"
	done
)

echo "ci_changes ok"
