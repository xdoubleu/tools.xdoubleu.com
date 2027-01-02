#!/usr/bin/env bash
# The web checks of one or more apps, by name; test-shared is everything but the apps.
# Usage: scripts/dev/web_apps.sh lint|test <app>...   or   scripts/dev/web_apps.sh test-shared
set -euo pipefail
cd "$(dirname "$0")/../../common/web/ui"

cmd=${1:?usage: web_apps.sh lint|test|test-shared [app...]}
shift
dirs=() globs=() include=() gate=()
for app in "$@"; do
	dirs+=("../../../apps/$app/web") globs+=("../../../apps/$app/web/**/*.{ts,tsx}")
	include+=(--coverage.include="../../../apps/$app/web/**/*.{ts,tsx}") gate+=(--include "apps/$app/web/**")
done
# Ratchet: just below the lowest app; raise as it improves. Learning paths has a lower one.
floor=(--coverage.thresholds.branches=88 --coverage.thresholds.functions=92)
case " $* " in
*" learningpaths "*) floor=(--coverage.thresholds.statements=89 --coverage.thresholds.branches=88
	--coverage.thresholds.functions=86 --coverage.thresholds.lines=90) ;;
esac
case $cmd in
lint)
	npx eslint --no-error-on-unmatched-pattern "${dirs[@]}"
	npx prettier --check --no-error-on-unmatched-pattern "${globs[@]}"
	exit
	;;
# The page server's tests go through the apps' pages, so they count for the app too.
test) npx vitest run --coverage "${floor[@]}" "${include[@]}" "${dirs[@]/%//}" ../server/tests/ ;;
test-shared)
	COVERAGE_WITHOUT_APPS=1 npx vitest run --coverage "$PWD/__tests__/" ../server/tests/
	gate=(--exclude 'apps/**')
	;;
esac
cd ../../..
./scripts/ci/diff_coverage.sh lcov "${gate[@]}" common/web/ui/coverage/lcov.info
