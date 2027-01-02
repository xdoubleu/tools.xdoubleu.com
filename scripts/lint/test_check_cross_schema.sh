#!/usr/bin/env bash
# Exercises check_cross_schema.sh against a synthetic api/ tree: an app's own
# schemas pass; another app's reads, writes and foreign keys fail with
# file:line; test files and comments are ignored.
set -uo pipefail

SCRIPT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/check_cross_schema.sh"

fail_count=0
pass() { printf 'PASS: %s\n' "$1"; }
fail() { printf 'FAIL: %s\n%s\n' "$1" "$2"; fail_count=$((fail_count + 1)); }

WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT

api="$WORK/api"
for app in food books feeds; do
  mkdir -p "$api/apps/$app/migrations" "$api/apps/$app/internal/repositories"
done
mkdir -p "$api/scripts/lint"
cp "$SCRIPT" "$api/scripts/lint/"

# put FILE CONTENT: (re)write a file under the synthetic api/.
put() { printf '%s\n' "$2" > "$api/$1"; }
clear_case() { rm -f "$api"/apps/*/internal/repositories/case* "$api"/apps/*/migrations/case*; }

check() { (cd "$api" && ./scripts/lint/check_cross_schema.sh 2>&1); }

# expect_pass NAME. expect_fail NAME PATTERN: non-zero exit printing PATTERN.
expect_pass() {
  local out
  if out=$(check); then pass "$1"; else fail "$1" "$out"; fi
}
expect_fail() {
  local out
  if out=$(check); then
    fail "$1" "expected a failure, got: $out"
  elif printf '%s' "$out" | grep -qF -- "$2"; then
    pass "$1"
  else
    fail "$1" "$out"
  fi
}

repo=apps/books/internal/repositories/case.go
food=apps/food/internal/repositories/case.go

clear_case
put "$food" 'const q = `SELECT 1 FROM mealplans.plans p JOIN recipes.recipes r ON true`'
put apps/food/migrations/case.sql 'plan_id UUID REFERENCES mealplans.plans (id)'
expect_pass 'the food app owns the three food schemas'

clear_case
put "$repo" 'const q = `SELECT 1 FROM feeds.items`'
expect_fail 'read of another app' 'apps/books/internal/repositories/case.go:1: books may not read feeds.items'

clear_case
put "$repo" 'const q = `SELECT 1 FROM recipes.recipes`'
expect_fail 'read of a schema an app was merged from' 'books may not read recipes.recipes'

clear_case
put "$food" 'const q = `UPDATE books.books SET x = 1`'
expect_fail 'write of another app' 'food may not write books.books'

clear_case
put apps/books/migrations/case.sql 'feed_id UUID REFERENCES feeds.feeds (id)'
expect_fail 'foreign key onto another app' 'books may not read feeds.feeds'

clear_case
put "$repo" 'const q = `
  SELECT 1
  FROM
    feeds.items`'
expect_fail 'reference split across lines' 'case.go:3: books may not read feeds.items'

clear_case
put apps/books/internal/repositories/case_test.go 'const q = `INSERT INTO feeds.feeds (id) VALUES (1)`'
expect_pass 'test files are exempt'

clear_case
put apps/books/internal/repositories/case.go '// reads feeds.items for the cover
const q = `SELECT 1`'
put apps/books/migrations/case.sql '-- INSERT INTO feeds.feeds is documented, not run'
expect_pass 'comments are ignored'

clear_case
put apps/books/internal/repositories/case.go 'const q = `SELECT 1 FROM global.families JOIN books.books ON true`'
expect_pass 'own and shared schemas are not cross-schema'

if [ "$fail_count" -ne 0 ]; then
  printf '\n%d case(s) failed\n' "$fail_count"
  exit 1
fi
