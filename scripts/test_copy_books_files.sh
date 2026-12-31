#!/usr/bin/env bash
# Exercises scripts/copy_books_files.sh against stand-in S3 buckets served by
# rclone in Docker.
set -euo pipefail
cd "$(dirname "$0")/.."

net=books-copy-test-$$
img=rclone/rclone:1.72@sha256:0eb18825ac9732c21c11d654007170572bbd495352bb6dbb624f18e4f462c496
old=toolsxdoubleucom-prod
new=books
cleanup() {
	docker rm -fv "$net-r2" >/dev/null 2>&1 || true
	docker network rm "$net" >/dev/null 2>&1 || true
}
trap cleanup EXIT
fail() { echo "FAIL: $*" >&2; exit 1; }
pass() { echo "PASS: $*"; }
r2() { docker exec "$net-r2" sh -c "$1"; }
copy() {
	DOCKER_NETWORK=$net BOOKS_R2_ENDPOINT=http://r2.test:9000 S3_PROVIDER=Other \
		R2_ACCESS_KEY_ID=test R2_SECRET_ACCESS_KEY=testtest \
		BOOKS_R2_ACCESS_KEY_ID=test BOOKS_R2_SECRET_ACCESS_KEY=testtest \
		scripts/copy_books_files.sh
}

docker network create "$net" >/dev/null
docker run -d --name "$net-r2" --network "$net" --network-alias r2.test --entrypoint sh "$img" \
	-c "mkdir -p /r2/$old/books /r2/$new && exec rclone serve s3 --addr :9000 --dir-cache-time 0 --auth-key test,testtest /r2" >/dev/null
sleep 1
r2 "mkdir -p /r2/$old/books/b1 && printf epub > /r2/$old/books/b1/book.epub && printf cover > /r2/$old/books/b1/cover.jpg"
r2 "mkdir -p /r2/$old/books/b2 && printf kepub > /r2/$old/books/b2/book.kepub"

out=$(copy) || fail "copying the Books files"
grep -q "every file is in its own bucket (3)" <<<"$out" || fail "copy did not report three files: $out"
[ "$(r2 "find /r2/$new -type f | sed 's#/r2/$new/##' | LC_ALL=C sort")" = "$(printf 'books/b1/book.epub\nbooks/b1/cover.jpg\nbooks/b2/book.kepub')" ] ||
	fail "keys were not preserved in the new bucket"
r2 "test -f /r2/$old/books/b1/book.epub && test -f /r2/$old/books/b2/book.kepub" || fail "old bucket was changed"
pass "copies every file, preserves keys, leaves the old bucket alone"

r2 "printf newer > /r2/$old/books/b1/book.epub && printf extra > /r2/$old/books/b2/cover.jpg && printf last > /r2/$old/books/b3.epub"
out=$(copy) || fail "copying the files added during the switch"
grep -q "every file is in its own bucket (5)" <<<"$out" || fail "second copy did not report five files: $out"
[ "$(r2 "cat /r2/$new/books/b1/book.epub")" = epub ] || fail "existing file in the new bucket was overwritten"
r2 "test -f /r2/$new/books/b2/cover.jpg && test -f /r2/$new/books/b3.epub" || fail "new file was not copied"
pass "runs again after the switch, ignores existing files and copies the rest"

r2 "rm -rf /r2/$new"
if copy >/dev/null 2>&1; then
	fail "copy succeeded without the new bucket"
fi
r2 "test -f /r2/$old/books/b1/book.epub" || fail "failed copy changed the old bucket"
pass "fails when the new bucket is missing"

if env -u BOOKS_R2_ENDPOINT DOCKER_NETWORK=$net S3_PROVIDER=Other \
	R2_ACCESS_KEY_ID=test R2_SECRET_ACCESS_KEY=testtest \
	BOOKS_R2_ACCESS_KEY_ID=test BOOKS_R2_SECRET_ACCESS_KEY=testtest \
	scripts/copy_books_files.sh >/dev/null 2>&1; then
	fail "copy succeeded without BOOKS_R2_ENDPOINT"
fi
if env -u BOOKS_R2_ACCESS_KEY_ID DOCKER_NETWORK=$net BOOKS_R2_ENDPOINT=http://r2.test:9000 S3_PROVIDER=Other \
	R2_ACCESS_KEY_ID=test R2_SECRET_ACCESS_KEY=testtest \
	BOOKS_R2_SECRET_ACCESS_KEY=testtest \
	scripts/copy_books_files.sh >/dev/null 2>&1; then
	fail "copy succeeded without the new key"
fi
pass "fails when the endpoint or new key is missing"
