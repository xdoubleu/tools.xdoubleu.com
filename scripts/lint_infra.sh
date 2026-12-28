#!/usr/bin/env bash
# Validate the Prometheus and OpenTofu configs pre-merge: infra-apply runs
# after merge and doesn't fail on a malformed prometheus.yml.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
infra_dir="$repo_root/infra"

# Keep in step with infra/prometheus-compose.yml's image tag.
prom_image="prom/prometheus:v3.17.0"

echo "==> promtool check config (infra/prometheus.yml)"
# promtool fails if the `api` job's credentials_file is missing; stub it.
if command -v promtool >/dev/null 2>&1; then
	stub="$(mktemp -d)"
	trap 'rm -rf "$stub"' EXIT
	sed "s#/etc/prometheus/#$stub/#g" "$infra_dir/prometheus.yml" >"$stub/prometheus.yml"
	: >"$stub/ingest_secret"
	cp "$infra_dir/prometheus-rules/alerts.yml" "$stub/alerts.yml"
	promtool check config "$stub/prometheus.yml"
else
	docker run --rm \
		--entrypoint promtool \
		-v "$infra_dir/prometheus.yml:/prometheus.yml:ro" \
		-v /dev/null:/etc/prometheus/ingest_secret:ro \
		-v "$infra_dir/prometheus-rules/alerts.yml:/etc/prometheus/alerts.yml:ro" \
		"$prom_image" check config /prometheus.yml
fi

"$repo_root/scripts/lint_prometheus_rules.sh"

# Keep in step with infra/prometheus-compose.yml's image tag.
alert_image="prom/alertmanager:v0.35.1"
run_amtool() {
	if command -v amtool >/dev/null 2>&1; then
		command amtool "$@" --config.file="$infra_dir/alertmanager.yml"
	else
		docker run --rm --entrypoint amtool -v "$infra_dir/alertmanager.yml:/a.yml:ro" \
			"$alert_image" "$@" --config.file=/a.yml
	fi
}
echo "==> urgent alerts go to Slack and the factory, the rest only to the factory"
run_amtool config routes test --verify.receivers=slack,factory severity=critical
run_amtool config routes test --verify.receivers=factory severity=warning

echo "==> tofu fmt -check (infra/)"
tofu -chdir="$infra_dir" fmt -check -diff

# -backend=false: no remote state or credentials needed.
echo "==> tofu init -backend=false (infra/)"
tofu -chdir="$infra_dir" init -backend=false -input=false >/dev/null

echo "==> tofu validate (infra/)"
tofu -chdir="$infra_dir" validate

# An apply must never reboot the server: it is not managed here (var.server_id),
# and no script may reboot it. Only unattended-upgrades may, at a set quiet hour.
echo "==> no reboot path in infra/"
if grep -nE '^resource "hcloud_server"' "$infra_dir"/*.tf; then
	echo "infra must not manage hcloud_server: a replace reboots production" >&2
	exit 1
fi
if grep -nE '(^|[^[:alnum:]_-])(reboot|shutdown|poweroff)([[:space:]]|$)|systemctl[[:space:]]+(reboot|poweroff)' \
	"$infra_dir"/*.sh "$infra_dir"/*.tf | grep -vE '^[^:]+:[0-9]+:[[:space:]]*#'; then
	echo "infra scripts must not reboot the server" >&2
	exit 1
fi

if grep -q 'Automatic-Reboot "true"' "$infra_dir/harden.sh" &&
	! grep -qE 'Automatic-Reboot-Time "[0-9]{2}:[0-9]{2}"' "$infra_dir/harden.sh"; then
	echo "without Automatic-Reboot-Time it reboots right after an update" >&2
	exit 1
fi

echo "ok: prometheus.yml + OpenTofu config valid"
