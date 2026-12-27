#!/usr/bin/env bash
# The one list of CI checks: `make ci` runs them locally and the workflows run
# them by name. Selects checks with scripts/ci_changes.sh (changed files vs the
# base), prints one `<status> <name>` line per check and writes a JSON summary to
# $CI_REPORT (default: ci-report.json in the git dir). Checks needing a tool or
# platform that is missing here (docker buildx, nix, macOS, tofu) report "skipped (reason)".
# Env: CI_ALL=1 runs every check regardless of the diff; CI_DRY=1 lists the plan
# without running; CI_ONLY=a,b runs exactly those checks, whatever the diff, and
# fails on an unknown name or a missing tool (how the workflows call it); PR_LABELS / PR_BODY feed the feature-gate evidence check.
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
logdir=$(mktemp -d)

declare -A f
if [ -n "${CI_ALL:-}" ] || [ -n "${CI_ONLY:-}" ]; then
	for k in proto api web app_api app_web shared_api shared_web kobo_gateway factory_runner infra pocket_id cloudflare flake deployable app_images; do f[$k]=true; done
else
	while IFS='=' read -r k v; do f[$k]=$v; done < <(scripts/ci_changes.sh "$base")
fi

seen=""
names=() statuses=() details=() tails=()
failed=0
record() { # record <name> <status> [detail]
	names+=("$1") statuses+=("$2") details+=("${3:-}") tails+=("${4:-}")
	printf '%-8s %s%s\n' "$2" "$1" "${3:+ ($3)}"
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
	if [ "$when" != always ] && [ "${f[$when]:-false}" != true ]; then
		record "$name" skipped "no matching changes"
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
		record "$name" "$missing" "$lacks"
		[ "$missing" != fail ] || failed=1
		return
	fi
	if [ -n "${CI_DRY:-}" ]; then
		record "$name" planned
		return
	fi
	# The factory runner reads these to name the checks that ran.
	echo "==> $name"
	local log="$logdir/${name//[^A-Za-z0-9._-]/_}.log"
	local ok=0
	# A workflow runs one check per step, so its output goes straight to the log.
	if [ -n "${CI_ONLY:-}" ]; then
		(cd "$root/$dir" && "$@") 2>&1 | tee "$log" || ok=1
	else
		(cd "$root/$dir" && "$@") >"$log" 2>&1 || ok=1
	fi
	if [ $ok = 0 ]; then
		record "$name" pass
	else
		record "$name" fail "log: $log" "$(tail -n 40 "$log" | tr -d '\000-\010\013-\037\177')"
		[ -n "${CI_ONLY:-}" ] || tail -n 20 "$log" | sed 's/^/    /'
		failed=1
	fi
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
check app-api-lint app_api golangci-lint . sh_ 'make lint/apps APPS="$API_APPS"'
check app-api-test app_api go . sh_ './scripts/sandbox_postgres.sh && make test/cov/apps APPS="$API_APPS"'
check app-web-lint app_web npm . sh_ 'npm ci && ./scripts/web_apps.sh lint $WEB_APPS'
check app-web-test app_web npm . sh_ './scripts/web_apps.sh test $WEB_APPS'

# The shared code, and what only shows over the whole repo.
check api-lint api golangci-lint . sh_ 'make lint/shared'
check api-test shared_api go . sh_ './scripts/sandbox_postgres.sh && make test/cov/shared'
check web-lint web npm . sh_ 'npm ci && npm run lint:shared -w web'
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
	record "repo-checks: feature-gate" skipped "PR_LABELS/PR_BODY unset"
fi

# Migrations merged off one base can collide on main; BASE_REF=HEAD leaves only
# the duplicate-version check.
check migration-versions always - . env BASE_REF=HEAD ./scripts/check_migration_versions.sh

# infra-lint, pocket-id-lint, cloudflare-lint, flake
check infra-lint infra tofu . make lint/infra
check pocket-id-lint pocket_id tofu . make lint/pocket-id
check cloudflare-lint cloudflare tofu . make lint/cloudflare
check flake flake nix . make flake/build
# A workflow edit sets the flake flag too.
check lint/workflows flake actionlint . make lint/workflows

# builds
check build-api deployable buildx . docker build -f Dockerfile -t ci-local-api .
check build-apps app_images buildx . sh_ 'for app in $(scripts/ci_changes.sh | sed -n "s/^apps=//p" | jq -r ".[]"); do docker build -f platform/web/Dockerfile --target app --build-arg APP=$app -t ci-local-$app .; done'
check build-kobo-gateway deployable darwin kobo-gateway make build
check build-factory-runner deployable darwin factory-runner make build

IFS=, read -ra wanted <<<"${CI_ONLY:-}"
for name in "${wanted[@]}"; do
	if [[ ",$seen," != *",$name,"* ]]; then
		record "$name" fail "no such check"
		failed=1
	fi
done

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
echo "report: $report"
exit $failed
