#!/usr/bin/env bash
# Copies a service's files from the bucket it shared to its own, which has the same
# name as the service. Fails when one is missing there afterwards, so the deploy stops
# before the switch. Never overwrites or deletes; safe to run on every deploy.
# Usage: scripts/copy_service_files.sh <service>
# Env: OLD_ACCESS_KEY_ID, OLD_SECRET_ACCESS_KEY, NEW_ACCESS_KEY_ID, NEW_SECRET_ACCESS_KEY, R2_ENDPOINT
set -euo pipefail
service=$1
old=${OLD_BUCKET:-toolsxdoubleucom-services-prod}

for side in OLD NEW; do
	id=${side}_ACCESS_KEY_ID secret=${side}_SECRET_ACCESS_KEY
	[ -n "${!id:-}" ] && [ -n "${!secret:-}" ] || { echo "::error::$id or $secret is missing" >&2; exit 1; }
	export "RCLONE_CONFIG_${side}_TYPE=s3" "RCLONE_CONFIG_${side}_PROVIDER=${S3_PROVIDER:-Cloudflare}" \
		"RCLONE_CONFIG_${side}_ENDPOINT=${R2_ENDPOINT:?}" "RCLONE_CONFIG_${side}_ACCESS_KEY_ID=${!id}" \
		"RCLONE_CONFIG_${side}_SECRET_ACCESS_KEY=${!secret}" \
		"RCLONE_CONFIG_${side}_NO_CHECK_BUCKET=true" # The keys may only touch files, not buckets.
done
args=()
for name in $(compgen -e RCLONE_CONFIG_); do args+=(-e "$name"); done
rclone() {
	docker run --rm ${DOCKER_NETWORK:+--network "$DOCKER_NETWORK"} "${args[@]}" \
		rclone/rclone:1.72@sha256:0eb18825ac9732c21c11d654007170572bbd495352bb6dbb624f18e4f462c496 "$@"
}
# The names of the files are not for the public log.
rclone copy --ignore-existing --quiet "old:$old/$service" "new:$service/$service" >/dev/null 2>&1 ||
	{ echo "::error::copying the files of $service failed: is the bucket '$service' there, and may both keys in?" >&2; exit 1; }
# By name only: the service may have replaced one in its own bucket since.
files() { rclone lsf -R --files-only "$1" 2>/dev/null | LC_ALL=C sort; }
there=$(files "new:$service/$service")
missing=$(LC_ALL=C comm -23 <(files "old:$old/$service") <(echo "$there") | wc -l)
[ "$missing" -eq 0 ] || { echo "::error::$((missing)) files of $service are not in its own bucket" >&2; exit 1; }
echo "$service: every file is in its own bucket ($(grep -c . <<<"$there" || true))"
