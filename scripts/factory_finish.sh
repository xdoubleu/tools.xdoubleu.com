#!/usr/bin/env bash
# Factory-job finish step: runs the gates for the modules changed since the base
# ref, offline (no gh, no docker), and prints the outcome's final "Checks:" line.
# Usage: scripts/factory_finish.sh [base-ref]   (default origin/main, else main)
# Exit 0 only when every gate passed or is left to CI.
set -uo pipefail

cd "$(git rev-parse --show-toplevel)"
# Full gate output survives in the git dir (not /tmp) so a lost shell or pty
# cannot take the failure details with it: read it with `tail` afterwards.
# The last run's Checks: line is recorded here for the runner, which refuses to
# publish a job whose last run failed, whatever its outcome file says.
result=$(git rev-parse --absolute-git-dir)/factory-finish-result
log=${FACTORY_FINISH_LOG:-$(git rev-parse --absolute-git-dir)/factory-finish.log}
exec 2> >(tee "$log" >&2)
echo "full output: $log" >&2
base=${1:-origin/main}
git rev-parse --verify -q "$base" >/dev/null || base=main
# A long job can fall behind the base: merge it first so conflicts surface now.
# The fetch can fail offline; then the base may be stale, so ADR numbers are
# only checked against what it has.
git fetch --quiet origin main 2>/dev/null || true
if git rev-parse --verify -q "$base" >/dev/null && ! git merge-base --is-ancestor "$base" HEAD; then
	git merge --no-edit "$base" >&2 || {
		git merge --abort
		echo "Checks: merge=fail ($base conflicts: merge it, resolve, commit)" | tee "$result"
		exit 1
	}
fi
# Two ADRs with one number (a parallel branch took it) fail here, not in the PR.
dup=$(ls docs 2>/dev/null | sed -n 's/^adr-\([0-9]\{4\}\)-.*/\1/p' | sort | uniq -d | head -1)
if [ -n "$dup" ]; then
	echo "Checks: adr=fail (number $dup used twice in docs/: renumber your ADR and its AGENTS.md index line)" | tee "$result"
	exit 1
fi
# A killed run leaves vitest's coverage lock behind (pid reused); drop it when no vitest runs.
pgrep -f vitest >/dev/null 2>&1 || rm -f /tmp/vitest-coverage-*.lock
files=$( { git diff --name-only "$base"...HEAD; git diff --name-only HEAD; } 2>/dev/null | sort -u)

touched() { grep -q "^$1/" <<<"$files"; }
declare -A res
rd=$(mktemp -d)
trap 'rm -rf "$rd"' EXIT
# Passed gates are cached per working-tree hash in the git dir, so a rerun after
# a killed run (the shell caps a command at 600s) skips them and resumes.
tree=$(
	idx=$(mktemp -u)
	GIT_INDEX_FILE=$idx git read-tree HEAD 2>/dev/null && GIT_INDEX_FILE=$idx git add -A >/dev/null 2>&1 &&
		GIT_INDEX_FILE=$idx git write-tree 2>/dev/null
	rm -f "$idx"
)
cache=$(git rev-parse --absolute-git-dir)/factory-finish-cache
exec 3>&2 # live progress markers; gate output itself is buffered per group
started=$SECONDS
# The sandbox host's file table is shared and occasionally exhausted, failing a
# gate with a transient error — a spawn, or a binary that cannot open a shared
# library — that passes on rerun: retry on those signatures only.
transient='too many open files|could not spawn|posix_spawn|error while loading shared libraries|cannot open shared object file|libonig|go-build/[0-9a-f]{2}/[^ ]*: no such file'
# Names the biggest fd holders (the file table is system-wide, so a ulimit does not help).
fd_holders() {
	awk '{printf "file-nr: open=%s max=%s\n", $1, $3}' /proc/sys/fs/file-nr 2>/dev/null
	for p in /proc/[0-9]*; do
		echo "$(ls "$p/fd" 2>/dev/null | wc -l) $(tr '\0' ' ' <"$p/cmdline" 2>/dev/null | cut -c1-100)"
	done | sort -rn | head -5
}
run() { # run <gate> <dir> <cmd...>; records "gate result seconds" in $rd/results
	local gate=$1 dir=$2 out attempt t0=$SECONDS result=fail
	shift 2
	local key=""
	if [ -n "$tree" ]; then
		key=$cache/$(printf '%s\0' "$tree" "$gate" "$dir" "$@" | sha1sum | cut -d' ' -f1)
		if [ -e "$key" ]; then
			echo "$gate pass 0" >>"$rd/results"
			echo "== $gate: $dir: pass (cached for this tree)" >&3
			return
		fi
	fi
	out=$(mktemp)
	for attempt in 1 2 3; do
		echo "== $gate: $dir: $*" >&2
		(cd "$dir" && "$@") 2>&1 | tee "$out" >&2
		if [ "${PIPESTATUS[0]}" -eq 0 ]; then
			result=pass
			break
		fi
		grep -qiE "$transient" "$out" || break
		fd_holders >&2
		echo "== $gate: file-table exhaustion, retrying in 30s ($attempt/3)" >&2
		sleep "${FACTORY_FINISH_RETRY_SLEEP:-30}"
	done
	if [ "$result" = fail ]; then
		# Keep the failing lines for the summary, which the group replay buries.
		{
			echo "== $gate: $dir: $*"
			lines=$(grep -E '^[^ ]+:[0-9]+(:[0-9]+)?: |^(--- FAIL|FAIL|panic:|Error:)' "$out" | head -20)
			echo "${lines:-$(tail -5 "$out")}"
		} >>"$rd/failures"
	fi
	rm -f "$out"
	[ "$result" = pass ] && [ -n "$key" ] && mkdir -p "$cache" && : >"$key"
	echo "$gate $result $((SECONDS - t0))" >>"$rd/results"
	echo "== $gate: $dir: $result in $((SECONDS - t0))s" >&3
	[ "$result" = pass ]
}

# Groups touch different modules, so they run in parallel; each group's output is
# buffered and replayed whole, in start order, once every group is done.
pids=()
group() { # group <fn>: run it in the background
	local n=${#pids[@]}
	("$1") >"$rd/out.$n" 2>&1 &
	pids+=($!)
}
# golangci-lint refuses concurrent runs, so Go lints take a shared lock.
golint() { flock "$rd/golangci.lock" "$@"; }
gate_go() { # gate_go <module> [skip-lint]
	# A failed lint skips the slow tests: fix it and rerun, not wait ~10 min for it.
	[ "${2:-}" = skip-lint ] || run lint "$1" golint make lint || return 0
	if [ "$1" = api ]; then
		# Without Postgres the DB-backed tests cannot run and changed-line coverage
		# would be overstated: report the test gate as not run, never pass.
		scripts/sandbox_postgres.sh >&2 || true
		if ! pg_isready -q -h 127.0.0.1; then
			echo "== test: api: no Postgres, coverage not measured" >&2
			: >"$rd/nopg"
			return
		fi
	fi
	run test "$1" make test/cov/diff
	# CI's api-test also runs the messy-reads suite.
	[ "$1" = api ] && run test api make test/reads
}
# CI's macOS build fails on an untidy go.mod that Linux builds tolerate; a change in
# a replaced module (wardkeep, wardcase, selfupdate) can leave its importers untidy.
gate_tidy() {
	local m
	for m in api factory-runner wardkeep wardcase selfupdate; do
		[ -f "$m/go.mod" ] && run tidy "$m" go mod tidy -diff
	done
}
# wardkeep follows api: its coverage reads the profile the api tests leave.
# Both lints run before any test, so a lint failure in either surfaces in minutes.
gate_api() {
	local lint_ok=1
	run lint api golint make lint || lint_ok=0
	if touched wardkeep; then run lint wardkeep golint make lint || lint_ok=0; fi
	[ "$lint_ok" = 1 ] || return 0
	gate_go api skip-lint
	if touched wardkeep && [ ! -e "$rd/nopg" ]; then gate_go wardkeep skip-lint; fi
}
# CI also runs macOS: vet and compile the packages and tests for darwin here.
gate_runner_own() { gate_go factory-runner; run lint factory-runner golint make lint/darwin; run build factory-runner make check/darwin; }
gate_kobo() { run lint kobo-gateway golint make lint; run lint kobo-gateway golint make lint/darwin; run test kobo-gateway make test; }
gate_wardcase() { gate_go wardcase; run build wardcase make check/darwin; }
gate_selfupdate() { gate_go selfupdate; }
# factory-runner imports wardcase and selfupdate (replace directives): lint, build
# and test it when only a dependency changed.
gate_runner_dep() {
	run lint factory-runner golint make lint || return 0
	run build factory-runner go build ./...
	run build factory-runner make check/darwin
	run test factory-runner make test
}
gate_web() {
	run lint web npm run lint || return 0
	run test web npm run test:cov:diff
	run build web npm run build
}
gate_proto() {
	run proto api make proto/check/local
	{ touched web || [ -d web/node_modules ]; } && run proto web npm run generate:check:local
}

# The sandbox mounts an empty web/node_modules, so install when it has no binaries.
web_deps() { [ -x web/node_modules/.bin/vitest ] || (cd web && npm ci --prefer-offline) >&2; }
{ touched web || grep -q '\.proto$' <<<"$files"; } && web_deps
# CI pins golangci-lint and gosec through flake.lock: show what this shell runs,
# so a lint pass here is read against the PR's pin.
echo "golangci-lint: $(golangci-lint --version 2>&1 | head -1)" >&2
{ git diff --name-only "$base"...HEAD -- flake.lock | grep -q .; } &&
	echo "flake.lock changed: Go Lint is only proven by CI (tool versions may differ)" >&2
# The quick repo-wide gates run before the heavy groups start: alone they never
# meet the file-table exhaustion the parallel groups cause.
run docs . make lint/docs
# The unconditional repo-checks of `make ci` (scripts/ci.sh), which CI also runs.
for t in lint/docs/test lint/conflict-markers lint/workflows lint/script-modes lint/deploy-version lint/skills; do
	run repo . make "$t"
done
# api imports wardkeep, so a wardkeep change re-runs the api gates.
(touched api || touched wardkeep) && group gate_api
touched factory-runner && group gate_runner_own
touched kobo-gateway && group gate_kobo
touched wardcase && group gate_wardcase
touched selfupdate && group gate_selfupdate
if (touched wardcase || touched selfupdate) && ! touched factory-runner; then
	group gate_runner_dep
fi
(touched api || touched factory-runner || touched wardkeep || touched wardcase || touched selfupdate) && group gate_tidy
touched web && group gate_web
grep -q '\.proto$' <<<"$files" && group gate_proto
for i in "${!pids[@]}"; do
	wait "${pids[$i]}"
	cat "$rd/out.$i" >&2
done

[ -e "$rd/nopg" ] && res[test]="not run (no Postgres)"
if touched kobo-gateway; then
	res[build-mac]="not run (CI checks it)"
fi
if grep -q '^infra/' <<<"$files"; then
	res[lint-infra]="not run (CI checks it)"
fi
if grep -q '^infra/grafana/' <<<"$files"; then
	res[grafana-verify]="not run (CI checks it)"
fi
if [ -s "$rd/failures" ]; then
	{ echo "== failing output:"; cat "$rd/failures"; } >&2
fi
timing="Timing: total=$((SECONDS - started))s"
while read -r g r secs; do
	if [ "$r" = fail ]; then res[$g]=fail; else [ -n "${res[$g]:-}" ] || res[$g]=pass; fi
	timing+=" $g=${secs}s"
done <"$rd/results"
echo "$timing" >&2

line="Checks:"
sep=" "
fail=0
for g in lint test build proto docs repo build-mac lint-infra grafana-verify; do
	[ -n "${res[$g]:-}" ] || continue
	line+="$sep$g=${res[$g]}"
	sep=", "
	[ "${res[$g]}" = fail ] && fail=1
done
echo "$line" | tee "$result"
exit $fail
