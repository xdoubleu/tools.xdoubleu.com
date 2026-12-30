#!/usr/bin/env bash
# The one list of CI checks: `make ci` runs them locally and the workflows run
# them by name. Selects checks with scripts/ci_changes.sh (changed files vs the
# base), prints one `<status> <name>` line per check and writes a JSON summary to
# $CI_REPORT (default: ci-report.json in the git dir). Checks needing a tool or
# platform that is missing here (docker buildx, nix, macOS, tofu) report "skipped (reason)".
# Env: CI_ALL=1 runs every check regardless of the diff; CI_DRY=1 lists the plan
# without running; CI_ONLY=a,b runs exactly those checks, whatever the diff, and
# fails on an unknown name or a missing tool (how the workflows call it); CI_JOBS
# bounds concurrent DB test checks (default 2); PR_LABELS / PR_BODY feed the
# feature-gate evidence check.
# The api tests start a throwaway Postgres when none is listening.
# Re-runs itself in `nix develop` when nix is present and it isn't already.
# Usage: scripts/ci.sh [base-ref]   Exit 0 only when no check failed.
set -uo pipefail

cd "$(git rev-parse --show-toplevel)"
# Run with the flake's pinned tools, as CI does; PATH copies drift.
if [ -z "${IN_NIX_SHELL:-}" ] && command -v nix >/dev/null; then
	exec nix develop --command "$0" "$@"
fi
root=$PWD
base=${1:-origin/main}
report=${CI_REPORT:-$(git rev-parse --git-dir)/ci-report.json}
logdir=$(cd "$(mktemp -d)" && pwd)
resultdir="$logdir/results"
mkdir -p "$resultdir"
CI_JOBS=${CI_JOBS:-2}
case $CI_JOBS in
'' | *[!0-9]* | 0)
	echo "ci: CI_JOBS must be a positive integer" >&2
	exit 2
	;;
esac

declare -A f
if [ -n "${CI_ALL:-}" ] || [ -n "${CI_ONLY:-}" ]; then
	for k in proto api web app_api app_web shared_api shared_web kobo_gateway factory_runner infra pocket_id cloudflare flake deployable app_images; do f[$k]=true; done
else
	while IFS='=' read -r k v; do f[$k]=$v; done < <(scripts/ci_changes.sh "$base")
fi

seen=""
names=() statuses=() details=() tails=()
seq=0 next=0 failed=0
# record_at <index> <name> <status> [detail] [tail] [display]: background-safe;
# flush prints results in declaration order once each prefix is complete.
record_at() {
	local i=$1 name=$2 status=$3 detail=${4:-} tail=${5:-} show=${6:-}
	printf '%s' "$name" >"$resultdir/$i.name"
	printf '%s' "$status" >"$resultdir/$i.status"
	printf '%s' "$detail" >"$resultdir/$i.detail"
	printf '%s' "$tail" >"$resultdir/$i.tail"
	printf '%s' "$show" >"$resultdir/$i.show"
	: >"$resultdir/$i.done"
}
flush() {
	while [ -f "$resultdir/$next.done" ]; do
		local name status detail tail show
		name=$(cat "$resultdir/$next.name")
		status=$(cat "$resultdir/$next.status")
		detail=$(cat "$resultdir/$next.detail")
		tail=$(cat "$resultdir/$next.tail")
		show=$(cat "$resultdir/$next.show")
		names+=("$name") statuses+=("$status") details+=("$detail") tails+=("$tail")
		printf '%-8s %s%s\n' "$status" "$name" "${detail:+ ($detail)}"
		if [ "$status" = fail ]; then
			failed=1
			if [ -n "$show" ]; then printf '%s\n' "$show" | sed 's/^/    /'; fi
		fi
		next=$((next + 1))
	done
}

# Setup shared by web checks runs once per invocation, not once per check.
web_deps=0
ensure_web_deps() {
	[ "$web_deps" != 0 ] && return $((web_deps == 1 ? 0 : 1))
	local log="$logdir/npm-ci.log"
	if (cd "$root" && npm ci) >"$log" 2>&1; then
		web_deps=1
		return 0
	fi
	web_deps=2
	return 1
}
# Start the throwaway Postgres once, before parallel DB checks race to do it.
db_bootstrapped=0
ensure_postgres() {
	[ "$db_bootstrapped" = 1 ] && return 0
	db_bootstrapped=1
	[ -x "$root/scripts/sandbox_postgres.sh" ] || return 0
	(cd "$root" && ./scripts/sandbox_postgres.sh) >"$logdir/sandbox-postgres.log" 2>&1 || true
}

# Independent checks that may run concurrently; the rest run serially.
# Two DB checks use 2 x 4 packages x 8 connections, under Postgres max_connections=100.
parallel_names=" app-api-test api-test "
is_parallel() { [[ "$parallel_names" == *" $1 "* ]]; }
pids="" pids_words=0
wait_for_slot() {
	while [ "$pids_words" -ge "$CI_JOBS" ]; do
		local first=${pids%% *}
		wait "$first" 2>/dev/null || true
		if [ "$pids" = "$first" ]; then pids=""; else pids=${pids#"$first "}; fi
		pids_words=$((pids_words - 1))
	done
}

run_check() { # <index> <name> <dir> <db_run|-> <cmd...>
	local idx=$1 name=$2 dir=$3 db_run=$4
	shift 4
	local log="$logdir/${name//[^A-Za-z0-9._-]/_}.log"
	local ok=0
	# A workflow runs one check per step, so its output goes straight to the log.
	if [ -n "${CI_ONLY:-}" ]; then
		(
			cd "$root/$dir" || exit
			if [ -n "$db_run" ]; then export TEST_DB_RUN="$db_run" COVERAGE="$logdir/coverage.$name.out"; fi
			"$@"
		) 2>&1 | tee "$log" || ok=1
	else
		(
			cd "$root/$dir" || exit
			if [ -n "$db_run" ]; then export TEST_DB_RUN="$db_run" COVERAGE="$logdir/coverage.$name.out"; fi
			"$@"
		) >"$log" 2>&1 || ok=1
	fi
	if [ $ok = 0 ]; then
		record_at "$idx" "$name" pass
	else
		local tail show=""
		tail=$(tail -n 40 "$log" | tr -d '\000-\010\013-\037\177')
		[ -n "${CI_ONLY:-}" ] || show=$(tail -n 20 "$log")
		record_at "$idx" "$name" fail "log: $log" "$tail" "$show"
	fi
}

# check <name> <flag|always> <need> <dir> <cmd...>: need is a tool name, "buildx", "darwin" or "-".
check() {
	local name=$1 when=$2 need=$3 dir=$4
	shift 4
	local missing=skipped
	if [ -n "${CI_ONLY:-}" ]; then
		[[ ",$CI_ONLY," == *",$name,"* ]] || return 0
		seen+=",$name"
		missing=fail
		when=always
	fi
	local idx=$seq
	seq=$((seq + 1))
	if [ "$when" != always ] && [ "${f[$when]:-false}" != true ]; then
		record_at "$idx" "$name" skipped "no matching changes"
		flush
		return
	fi
	local lacks=""
	case $need in
	-) ;;
	darwin) [ "$(uname -s)" = Darwin ] || lacks="needs macOS" ;;
	buildx) docker buildx version >/dev/null 2>&1 || lacks="needs docker buildx" ;;
	*) command -v "$need" >/dev/null 2>&1 || lacks="needs $need" ;;
	esac
	if [ -n "$lacks" ]; then
		record_at "$idx" "$name" "$missing" "$lacks"
		flush
		return
	fi
	if [ -n "${CI_DRY:-}" ]; then
		record_at "$idx" "$name" planned
		flush
		return
	fi
	case $name in
	app-web-lint | app-web-test | web-lint | web-test)
		if ! ensure_web_deps; then
			local log="$logdir/npm-ci.log" tail show=""
			tail=$(tail -n 40 "$log" | tr -d '\000-\010\013-\037\177')
			[ -n "${CI_ONLY:-}" ] || show=$(tail -n 20 "$log")
			record_at "$idx" "$name" fail "npm ci failed; log: $log" "$tail" "$show"
			flush
			return
		fi
		;;
	esac
	local db_run=""
	if is_parallel "$name"; then
		ensure_postgres
		db_run="${name//[^A-Za-z0-9]/_}-$$-$RANDOM-$(date +%s)"
	fi
	# The factory runner reads these to name the checks that ran.
	echo "==> $name"
	if is_parallel "$name"; then
		wait_for_slot
		run_check "$idx" "$name" "$dir" "$db_run" "$@" &
		pids="${pids:+$pids }$!"
		pids_words=$((pids_words + 1))
	else
		run_check "$idx" "$name" "$dir" "$db_run" "$@"
	fi
	flush
}
sh_() { bash -euo pipefail -c "$1"; } # multi-step check body

# proto-check
check proto-check proto buf . sh_ 'buf generate && cd web && buf generate && cd .. && git diff --exit-code gen/ web/lib/gen/ && ./scripts/check_proto_local_versions.sh && buf lint'

# The apps, each by its own files. CI_APPS (a,b) picks them, as ci-app.yml does;
# otherwise the diff decides, and without a diff it is every app.
picked() { # picked <api|web>
	local list=${CI_APPS:-}
	if [ -z "$list" ] && [ -z "${CI_ALL:-}${CI_ONLY:-}" ]; then
		list=$(scripts/ci_changes.sh "$base" | sed -n "s/^$1_apps=\[\(.*\)\]$/\1/p" | tr -d '"')
	elif [ -z "$list" ]; then
		list=$(for d in apps/*/"$1"; do [ -d "$d" ] && basename "$(dirname "$d")"; done | paste -sd, -)
	fi
	tr ',' ' ' <<<"$list"
}
API_APPS=$(picked api) WEB_APPS=$(picked web)
export API_APPS WEB_APPS
check app-api-lint app_api golangci-lint . sh_ 'for app in $API_APPS; do make -C apps/$app lint/api || exit 1; done'
check app-api-test app_api go . sh_ './scripts/sandbox_postgres.sh && for app in $API_APPS; do make -C apps/$app test/api || exit 1; done'
check app-web-lint app_web npm . sh_ 'for app in $WEB_APPS; do make -C apps/$app lint/web || exit 1; done'
check app-web-test app_web npm . sh_ 'for app in $WEB_APPS; do make -C apps/$app test/web || exit 1; done'

# The shared code, and what only shows over the whole repo.
check api-lint api golangci-lint . sh_ 'make lint/shared'
check api-test shared_api go . sh_ './scripts/sandbox_postgres.sh && make test/cov/shared'
check web-lint web npm . sh_ 'npm run lint:shared -w web'
check web-test shared_web npm . sh_ './scripts/web_apps.sh test-shared'

# macOS modules
check kobo-gateway-lint kobo_gateway darwin . sh_ 'for d in kobo-gateway selfupdate; do (cd $d && golangci-lint run); done'
check kobo-gateway-test kobo_gateway darwin . sh_ 'for d in kobo-gateway selfupdate; do make -C $d test/cov/report; (cd $d && ../scripts/diff_coverage.sh go coverage.out); done'
check factory-runner-lint factory_runner darwin . sh_ 'for d in factory-runner selfupdate wardcase; do (cd $d && golangci-lint run); done'
check factory-runner-test factory_runner darwin . sh_ 'for d in factory-runner selfupdate wardcase; do make -C $d test/cov/report; (cd $d && ../scripts/diff_coverage.sh go coverage.out); done'

# repo-checks: unconditional, the same make targets the workflow calls
for t in lint/docs lint/docs/test lint/conflict-markers lint/script-modes lint/deploy-version; do
	check "repo-checks: $t" always - . make "$t"
done
if [ -n "${PR_LABELS+set}${PR_BODY+set}" ]; then
	check "repo-checks: feature-gate" always - . sh_ './scripts/check_feature_gate.sh && ./scripts/test_check_feature_gate.sh'
elif [ -z "${CI_ONLY:-}" ]; then
	idx=$seq
	seq=$((seq + 1))
	record_at "$idx" "repo-checks: feature-gate" skipped "PR_LABELS/PR_BODY unset"
	flush
fi

# Migrations merged off one base can collide on main; BASE_REF=HEAD leaves only
# the duplicate-version check.
check migration-versions always - . env BASE_REF=HEAD ./scripts/check_migration_versions.sh

# infra-lint, pocket-id-lint, flake
check infra-lint infra tofu . make lint/infra
check pocket-id-lint pocket_id tofu . make lint/pocket-id
check flake flake nix . make flake/build
# A workflow edit sets the flake flag too.
check lint/workflows flake actionlint . make lint/workflows

# builds
check build-api deployable buildx . docker build -f Dockerfile -t ci-local-api .
check build-apps app_images buildx . sh_ 'for app in $(scripts/ci_changes.sh | sed -n "s/^apps=//p" | jq -r ".[]"); do make -C apps/$app image || exit 1; done'
check build-kobo-gateway deployable darwin kobo-gateway make build
check build-factory-runner deployable darwin factory-runner make build

IFS=, read -ra wanted <<<"${CI_ONLY:-}"
for name in "${wanted[@]}"; do
	if [[ ",$seen," != *",$name,"* ]]; then
		idx=$seq
		seq=$((seq + 1))
		record_at "$idx" "$name" fail "no such check"
		flush
	fi
done
wait
flush

# JSON summary
esc() { local s=${1//\\/\\\\}; s=${s//\"/\\\"}; s=${s//$'\n'/\\n}; s=${s//$'\t'/\\t}; printf '%s' "$s"; }
{
	printf '{"base":"%s","ok":%s,"checks":[' "$(esc "$base")" "$([ $failed = 0 ] && echo true || echo false)"
	for i in "${!names[@]}"; do
		[ "$i" = 0 ] || printf ','
		printf '{"name":"%s","status":"%s","detail":"%s","tail":"%s"}' "$(esc "${names[$i]}")" "${statuses[$i]}" "$(esc "${details[$i]}")" "$(esc "${tails[$i]}")"
	done
	printf ']}\n'
} >"$report"
rm -rf "$resultdir"
echo "report: $report"
exit $failed
