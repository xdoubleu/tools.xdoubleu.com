#!/usr/bin/env bash
# Fails if the Kamal deploy-secret list disagrees across the three places it
# is declared:
#
#   1. infra/config/deploy.<svc>.yml -> env.secret:           (what Kamal injects)
#   2. .kamal/secrets                                    (shell script Kamal resolves each name from)
#   3. .github/workflows/*.yml        -> the
#      "Deploy <svc> via Kamal" step's env: block        (maps a repo Secret into that script's env)
#
# Otherwise a name added to (1) only passes every PR check and fails at
# `kamal deploy` post-merge on main.
#
# Run via `make lint/kamal-secrets`; paths resolve from the repo root.
# Kept POSIX-bash-3.2 clean (macOS).
set -euo pipefail

root="$(cd "$(dirname "$0")/../.." && pwd)"
secrets_file="$root/.kamal/secrets"
workflows="$root/.github/workflows"

status=0

# Newline-delimited list of names defined in .kamal/secrets (`NAME=$NAME`).
defined="$(grep -oE '^[A-Z0-9_]+=' "$secrets_file" | sed 's/=$//' | sort -u)"

# env.secret: list from a deploy config. The block is `  secret:` nested
# under `env:`, followed by `    - NAME` or `    - ENV_NAME:NAME` items until the
# indentation drops.
extract_config_secrets() {
	awk '
		/^  secret:[[:space:]]*$/ { inblock = 1; next }
		inblock && /^    - ([A-Z0-9_]+:)?[A-Z0-9_]+[[:space:]]*$/ { gsub(/[ \t-]/, ""); sub(/.*:/, ""); print; next }
		inblock && /^  [^ ]/ { inblock = 0 }
		inblock && /^[^ ]/   { inblock = 0 }
	' "$1" | sort -u
}

# env: keys of one `- name: Deploy <svc> via Kamal` step. Keys are indented 10 spaces; the block ends at the step's `run:`.
# Apps deploy together in one "Deploy apps via Kamal" step.
workflow_svc() { [ "$1" = app ] && echo apps || echo "$1"; }

extract_workflow_env_keys() {
	svc=$(workflow_svc "$1")
	awk -v svc="$svc" '
		$0 ~ "- name: Deploy " svc " via Kamal" { instep = 1; inenv = 0; next }
		instep && /^        env:[[:space:]]*$/ { inenv = 1; next }
		instep && /^        run:/ { exit }
		inenv && /^          [A-Z0-9_]+:/ { k = $1; sub(/:$/, "", k); print k }
	' "$workflows"/*.yml | sort -u
	# What the step itself exports.
	awk -v svc="$svc" '
		/^      - / { instep = $0 ~ "- name: Deploy " svc " via Kamal" }
		instep && /^[[:space:]]+export / { print }
	' "$workflows"/*.yml | grep -oE '[A-Z][A-Z0-9_]+=' | sed 's/=$//' || true
	# What scripts/infra/app_keys.sh makes from the main key, when the step uses it.
	if awk -v svc="$svc" '
		/^      - / { instep = $0 ~ "- name: Deploy " svc " via Kamal" }
		instep && /source scripts\/infra\/app_keys\.sh/ { found = 1 }
		END { exit !found }
	' "$workflows"/*.yml; then
		APPS_KEY=$(printf '0%.0s' {1..64}) bash -c \
			'unset GITHUB_ACTIONS; source "$1/scripts/infra/app_keys.sh"; env' _ "$root" |
			grep -oE '^[A-Z]+_(DB_PASSWORD|GATEWAY_KEY|CLIENT_SECRET|FAMILY_KEY|CONNECTIONS_KEY|[A-Z]+_KEY)='  | sed 's/=$//'
	fi
}

in_list() { grep -qxF "$1" <<<"$2"; }

check_service() {
	svc="$1"; config="$2"
	grep -qE '^  secret:' "$config" || return 0
	cfg_secrets="$(extract_config_secrets "$config")"
	env_keys="$(extract_workflow_env_keys "$svc")"

	if [ -z "$cfg_secrets" ]; then
		echo "ERROR: no env.secret entries parsed from $config — parser or file layout changed" >&2
		status=1; return
	fi
	if [ -z "$env_keys" ]; then
		echo "ERROR: no env: keys parsed from the 'Deploy $(workflow_svc "$svc") via Kamal' step in $workflows — parser or file layout changed" >&2
		status=1; return
	fi

	while IFS= read -r name; do
		[ -n "$name" ] || continue
		if ! in_list "$name" "$defined"; then
			echo "ERROR: $config lists secret '$name' in env.secret: but .kamal/secrets never defines it (add '$name=\$$name')" >&2
			status=1
		fi
		if ! in_list "$name" "$env_keys"; then
			echo "ERROR: $config lists secret '$name' in env.secret: but the 'Deploy $svc via Kamal' step never puts it in env: (add '$name: \${{ secrets.$name }}')" >&2
			status=1
		fi
	done <<<"$cfg_secrets"
}

for config in "$root"/infra/config/deploy.*.yml; do
	svc="$(basename "$config" .yml)"
	check_service "${svc#deploy.}" "$config"
done

# Informational only: names sitting in .kamal/secrets that no deploy config
# references. KAMAL_* are consumed by Kamal's own config schema (registry:
# auth), not via env.secret, so they are expected orphans.
all_cfg_secrets="$(for config in "$root"/infra/config/deploy.*.yml; do extract_config_secrets "$config"; done)"
while IFS= read -r name; do
	[ -n "$name" ] || continue
	case "$name" in KAMAL_*) continue ;; esac
	in_list "$name" "$all_cfg_secrets" || echo "note: .kamal/secrets defines '$name' but no deploy config references it (dead entry?)" >&2
done <<<"$defined"

if [ "$status" -ne 0 ]; then
	echo "" >&2
	echo "Kamal deploy-secret lists are inconsistent — see errors above." >&2
fi
exit "$status"
