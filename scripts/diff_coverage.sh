#!/usr/bin/env bash
# Run the changed-line coverage gate (github.com/xdoubleu/diff-coverage) from the current
# module or project directory: scripts/diff_coverage.sh go|lcov|merge ...
# Adds this repo's include/exclude globs; flags given later still apply.
set -euo pipefail

root=$(git rev-parse --show-toplevel)
# Pinned per module by the `tool` directive; web/ has no go.mod, so it uses the root's.
modroot=.
[ -f go.mod ] || modroot="$root"
bin=$(cd "$modroot" && go tool -n diff-coverage)

cmd=${1:?usage: diff_coverage.sh go|lcov|merge ...}
shift
case "$cmd" in
go)
  # AppKit code has no window server under go test; entry.go is process wiring;
  # jobapitest is a contract the api and runner modules run against their own stores;
  # sqlc code is generated from the query files.
  set -- --exclude '**/*_mock.go' --exclude '**/gen/**' --exclude '**/sqlc/**' \
    --exclude '**/menubar_darwin.go' --exclude 'cmd/factory-runner/entry.go' \
    --exclude '**/jobapitest/**' "$@"
  ;;
lcov)
  # Mirrors web/vite.config.ts test.coverage include/exclude (ts/tsx only, so no JSON data or generated READMEs).
  # Run from the repo root: the report's paths are relative to it.
  # A caller that names its own files (one app) gets only those.
  files=()
  case " $* " in
  *" --include "*) ;;
  *) for g in 'web/components/**' 'web/lib/**' 'web/hooks/**' 'web/app/**' 'web/src/**' 'apps/*/web/**' \
    'platform/web/app/**' 'platform/web/lib/**'; do files+=(--include "$g"); done ;;
  esac
  set -- ${files[@]+"${files[@]}"} \
    --exclude 'web/lib/gen/**' --exclude '**/*.json' --exclude '**/*.md' --exclude '**/*.sql' --exclude '**/*.css' --exclude '**/*.svg' --exclude '**/*.d.ts' --exclude 'web/src/main.tsx' --exclude 'platform/web/app/routes.ts' \
    --exclude '**/*.test.ts' --exclude '**/*.test.tsx' "$@"
  ;;
esac
exec "$bin" "$cmd" "$@"
