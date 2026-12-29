#!/usr/bin/env bash
# Copies a service's files from the folder with its own name to the top of its bucket.
# Fails when one is missing there afterwards, so the deploy stops before the switch.
# Never overwrites or deletes; safe to run on every deploy.
# Usage: scripts/copy_service_files.sh <service>
# Env: ACCESS_KEY_ID, SECRET_ACCESS_KEY, R2_ENDPOINT
set -euo pipefail
service=$1
[ -n "${ACCESS_KEY_ID:-}" ] && [ -n "${SECRET_ACCESS_KEY:-}" ] || { echo "::error::the key of $service's bucket is missing" >&2; exit 1; }
export RCLONE_CONFIG_R2_TYPE=s3 RCLONE_CONFIG_R2_PROVIDER="${S3_PROVIDER:-Cloudflare}" \
	RCLONE_CONFIG_R2_ENDPOINT="${R2_ENDPOINT:?}" RCLONE_CONFIG_R2_ACCESS_KEY_ID="$ACCESS_KEY_ID" \
	RCLONE_CONFIG_R2_SECRET_ACCESS_KEY="$SECRET_ACCESS_KEY" \
	RCLONE_CONFIG_R2_NO_CHECK_BUCKET=true # The key may only touch files, not buckets.
args=()
for name in $(compgen -e RCLONE_CONFIG_); do args+=(-e "$name"); done
rclone() {
	docker run --rm ${DOCKER_NETWORK:+--network "$DOCKER_NETWORK"} "${args[@]}" \
		rclone/rclone:1.72@sha256:0eb18825ac9732c21c11d654007170572bbd495352bb6dbb624f18e4f462c496 "$@"
}
# The names of the files are not for the public log.
rclone copy --ignore-existing --quiet "r2:$service/$service" "r2:$service" >/dev/null 2>&1 ||
	{ echo "::error::copying the files of $service failed" >&2; exit 1; }
# By name only: the service may have replaced one since.
files() { rclone lsf -R --files-only "$1" 2>/dev/null | LC_ALL=C sort; }
from=$(files "r2:$service/$service")
missing=$(LC_ALL=C comm -23 <(echo "$from") <(files "r2:$service") | grep -c . || true)
[ "$missing" -eq 0 ] || { echo "::error::$missing files of $service are not at the top of its bucket" >&2; exit 1; }
echo "$service: every file is at the top of its bucket ($(grep -c . <<<"$from" || true))"
