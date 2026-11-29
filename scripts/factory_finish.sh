#!/usr/bin/env bash
# Factory-job finish step: runs the gates for the modules changed since the base
# ref, offline (no gh, no docker), and prints the outcome's final "Checks:" line.
# Usage: scripts/factory_finish.sh [base-ref]   (default origin/main, else main)
# Exit 0 only when every gate passed or is left to CI.
set -uo pipefail

cd "$(git rev-parse --show-toplevel)"
# Full gate output survives in the git dir (not /tmp) so a lost shell or pty
# cannot take the failure details with it: read it with `tail` afterwards.
log=${FACTORY_FINISH_LOG:-$(git rev-parse --absolute-git-dir)/factory-finish.log}
exec 2> >(tee "$log" >&2)
echo "full output: $log" >&2
base=${1:-origin/main}
git rev-parse --verify -q "$base" >/dev/null || base=main
files=$( { git diff --name-only "$base"...HEAD; git diff --name-only HEAD; } 2>/dev/null | sort -u)

touched() { grep -q "^$1/" <<<"$files"; }
declare -A res
# The sandbox host's file table is shared and occasionally exhausted, failing a
# gate with a transient error that passes on rerun: retry on that signature only.
transient='too many open files|could not spawn|posix_spawn|go-build/[0-9a-f]{2}/[^ ]*: no such file'
# Names the biggest fd holders (the file table is system-wide, so a ulimit does not help).
fd_holders() {
	awk '{printf "file-nr: open=%s max=%s\n", $1, $3}' /proc/sys/fs/file-nr 2>/dev/null
	for p in /proc/[0-9]*; do
		echo "$(ls "$p/fd" 2>/dev/null | wc -l) $(tr '\0' ' ' <"$p/cmdline" 2>/dev/null | cut -c1-100)"
	done | sort -rn | head -5
}
run() { # run <gate> <dir> <cmd...>; any failure marks the gate fail
	local gate=$1 dir=$2 out attempt
	shift 2
	out=$(mktemp)
	for attempt in 1 2 3; do
		echo "== $gate: $dir: $*" >&2
		(cd "$dir" && "$@") 2>&1 | tee "$out" >&2
		if [ "${PIPESTATUS[0]}" -eq 0 ]; then
			[ "${res[$gate]:-pass}" = fail ] || res[$gate]=pass
			rm -f "$out"
			return
		fi
		grep -qiE "$transient" "$out" || break
		fd_holders >&2
		echo "== $gate: file-table exhaustion, retrying in 30s ($attempt/3)" >&2
		sleep "${FACTORY_FINISH_RETRY_SLEEP:-30}"
	done
	res[$gate]=fail
	rm -f "$out"
}

for m in api factory-runner wardcase selfupdate; do
	touched "$m" || continue
	[ "$m" = api ] && scripts/sandbox_postgres.sh >&2
	run lint "$m" make lint
	run test "$m" make test/cov/diff
done
# factory-runner imports wardcase and selfupdate (replace directives): lint, build
# and test it when only a dependency changed.
if (touched wardcase || touched selfupdate) && ! touched factory-runner; then
	run lint factory-runner make lint
	run build factory-runner go build ./...
	run test factory-runner make test
fi
if touched web; then
	run lint web npm run lint
	run test web npm run test:cov:diff
	run build web npm run build
fi
if touched kobo-gateway; then
	res[build-mac]="not run (CI checks it)"
fi
if grep -q '^infra/' <<<"$files"; then
	res[lint-infra]="not run (CI checks it)"
fi
if grep -q '^infra/grafana/' <<<"$files"; then
	res[grafana-verify]="not run (CI checks it)"
fi
if grep -q '\.proto$' <<<"$files"; then
	run proto api make proto/check/local
	touched web && run proto web npm run generate:check:local
fi
run docs . make lint/docs

line="Checks:"
sep=" "
fail=0
for g in lint test build proto docs build-mac lint-infra grafana-verify; do
	[ -n "${res[$g]:-}" ] || continue
	line+="$sep$g=${res[$g]}"
	sep=", "
	[ "${res[$g]}" = fail ] && fail=1
done
echo "$line"
exit $fail
