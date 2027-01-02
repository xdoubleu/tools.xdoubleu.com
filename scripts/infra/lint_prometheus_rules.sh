#!/usr/bin/env bash
# promtool check + unit-test the Prometheus alert rules, and fail when a rule has
# no test. Uses a local promtool, else the prometheus image through docker.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
rules_dir="$repo_root/infra/prometheus-rules"

# Keep in step with infra/prometheus-compose.yml's image tag.
prom_image="prom/prometheus:v3.16.0"

run_promtool() {
	if command -v promtool >/dev/null 2>&1; then
		(cd "$rules_dir" && command promtool "$@")
	else
		docker run --rm --entrypoint promtool -v "$rules_dir:/rules:ro" -w /rules "$prom_image" "$@"
	fi
}

echo "==> promtool check rules"
run_promtool check rules alerts.yml

echo "==> promtool test rules"
run_promtool test rules alerts_test.yml

echo "==> every alert has a test"
python3 - "$rules_dir" <<'PY'
import sys, yaml
d = sys.argv[1]
rules = {r["alert"] for g in yaml.safe_load(open(f"{d}/alerts.yml"))["groups"] for r in g["rules"]}
tested = {
    a["alertname"]
    for t in yaml.safe_load(open(f"{d}/alerts_test.yml"))["tests"]
    for a in t["alert_rule_test"]
    if a.get("exp_alerts")
}
if rules - tested:
    sys.exit(f"alerts without a firing test: {sorted(rules - tested)}")
PY
echo "ok: alert rules valid and tested"
