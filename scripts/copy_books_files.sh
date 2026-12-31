#!/usr/bin/env bash
# Copies Books' files from the old shared bucket to its own `books` bucket,
# keeping their keys. Fails when any file of the old bucket is missing in the
# new one, so the deploy stops before switching Books over. Never overwrites or
# deletes; safe to run on every deploy. Temporary until the old bucket is
# retired; remove with its deploy steps in a follow-up.
# Env: BOOKS_R2_ENDPOINT, old key: R2_ACCESS_KEY_ID, R2_SECRET_ACCESS_KEY,
#      new key: BOOKS_R2_ACCESS_KEY_ID, BOOKS_R2_SECRET_ACCESS_KEY
set -euo pipefail
old=toolsxdoubleucom-prod
new=books
[ -n "${BOOKS_R2_ENDPOINT:-}" ] || { echo "::error::BOOKS_R2_ENDPOINT is missing" >&2; exit 1; }
[ -n "${R2_ACCESS_KEY_ID:-}" ] && [ -n "${R2_SECRET_ACCESS_KEY:-}" ] ||
	{ echo "::error::the key of the old bucket is missing" >&2; exit 1; }
[ -n "${BOOKS_R2_ACCESS_KEY_ID:-}" ] && [ -n "${BOOKS_R2_SECRET_ACCESS_KEY:-}" ] ||
	{ echo "::error::the key of the books bucket is missing" >&2; exit 1; }

for side in OLD NEW; do
	case $side in
	OLD) id=R2_ACCESS_KEY_ID secret=R2_SECRET_ACCESS_KEY ;;
	NEW) id=BOOKS_R2_ACCESS_KEY_ID secret=BOOKS_R2_SECRET_ACCESS_KEY ;;
	esac
	export "RCLONE_CONFIG_${side}_TYPE=s3" "RCLONE_CONFIG_${side}_PROVIDER=${S3_PROVIDER:-Cloudflare}" \
		"RCLONE_CONFIG_${side}_ENDPOINT=${BOOKS_R2_ENDPOINT}" \
		"RCLONE_CONFIG_${side}_ACCESS_KEY_ID=${!id}" \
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
rclone copy --ignore-existing --quiet "old:$old/books" "new:$new/books" >/dev/null 2>&1 ||
	{ echo "::error::copying Books' files failed: is the bucket '$new' there, and may both keys in?" >&2; exit 1; }
# By name only: a file may have been replaced in the new bucket since.
files() { rclone lsf -R --files-only "$1" 2>/dev/null | LC_ALL=C sort; }
from=$(files "old:$old/books")
there=$(files "new:$new/books")
missing=$(LC_ALL=C comm -23 <(echo "$from") <(echo "$there") | grep -c . || true)
[ "$missing" -eq 0 ] || { echo "::error::$missing files of Books are not in its own bucket" >&2; exit 1; }
echo "books: every file is in its own bucket ($(grep -c . <<<"$there" || true))"
