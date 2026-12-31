#!/usr/bin/env bash
# Temporary during the move from tools-xdoubleu-com-tfstate to infra-state:
# copies both OpenTofu state objects into the new bucket without overwriting
# newer state, and fails unless both are present there. Remove once verified.
# Env: AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY, TF_STATE_R2_ENDPOINT
set -euo pipefail
old=tools-xdoubleu-com-tfstate
new=infra-state
keys=(infra/terraform.tfstate pocket-id/terraform.tfstate)
[ -n "${AWS_ACCESS_KEY_ID:-}" ] && [ -n "${AWS_SECRET_ACCESS_KEY:-}" ] && [ -n "${TF_STATE_R2_ENDPOINT:-}" ] ||
	{ echo "::error::the R2 state credentials or endpoint are missing" >&2; exit 1; }
export RCLONE_CONFIG_R2_TYPE=s3 RCLONE_CONFIG_R2_PROVIDER=Cloudflare \
	RCLONE_CONFIG_R2_ENDPOINT="$TF_STATE_R2_ENDPOINT" RCLONE_CONFIG_R2_ACCESS_KEY_ID="$AWS_ACCESS_KEY_ID" \
	RCLONE_CONFIG_R2_SECRET_ACCESS_KEY="$AWS_SECRET_ACCESS_KEY" \
	RCLONE_CONFIG_R2_NO_CHECK_BUCKET=true # The key may only touch objects, not buckets.
args=()
for name in $(compgen -e RCLONE_CONFIG_); do args+=(-e "$name"); done
rclone() {
	docker run --rm "${args[@]}" \
		rclone/rclone:1.72@sha256:0eb18825ac9732c21c11d654007170572bbd495352bb6dbb624f18e4f462c496 "$@"
}
present() {
	rclone lsf --files-only -R "r2:$1" 2>/dev/null | grep -Fx "$2" >/dev/null
}
for key in "${keys[@]}"; do
	# Already in the new bucket: never overwrite; it may be newer than the old copy.
	if present "$new" "$key"; then continue; fi
	rclone copyto --ignore-existing --quiet "r2:$old/$key" "r2:$new/$key" >/dev/null 2>&1 ||
		{ echo "::error::copying OpenTofu state to $new failed" >&2; exit 1; }
	present "$new" "$key" ||
		{ echo "::error::OpenTofu state is missing from $new after copying" >&2; exit 1; }
done
echo "OpenTofu state: both objects are in $new"
