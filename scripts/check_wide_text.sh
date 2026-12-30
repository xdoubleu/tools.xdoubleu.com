#!/usr/bin/env bash
# Wide TEXT columns never travel in list queries or RETURNING: a list selects
# whether the text exists (`<col> <> ''`, `<col> IS NOT NULL`), and only a
# single-row read fetches it. Any other read needs `// wide-text: <why>` within
# the 8 lines above. A const marked `// wide-text: single-row` must be marked at
# every use too.
# Test files are exempt.
set -euo pipefail
cd "$(dirname "$0")/.."

WIDE=${WIDE_TEXT_COLUMNS:-content_html}
status=0
files=$(find $(ls -d apps cmd kit platform 2>/dev/null) -name '*.go' ! -name '*_test.go' ! -path '*/gen/*' ! -path '*/sqlc/*')

consts=$(awk '/\/\/ wide-text: single-row/ { m = NR } m && NR - m <= 3 && match($0, /^const [A-Za-z0-9_]+/) { print substr($0, 7, RLENGTH - 6); m = 0 }' $files | sort -u)

for f in $files; do
  awk -v f="$f" -v wide="$WIDE" -v consts="$consts" '
    BEGIN { n = split(wide, W, " "); m = split(consts, C, "\n") }
    /\/\/ wide-text: [^ ]/ { mark = NR }
    /^[ \t]*\/\// { next }
    {
      marked = mark && NR - mark <= 8
      line = $0
      for (i = 1; i <= n; i++) {
        c = W[i]
        gsub(c "[ \t]*(<>|IS NOT NULL|IS NULL|= \\$|= CASE)", "", line)
        if (line ~ "(^|[^a-z_])" c "([^a-z_]|$)" && line !~ /INSERT INTO|\(feed_id, guid/ && !marked) {
          printf "%s:%d: full read of wide column %s; select %s <> %s, or mark the read // wide-text: <why>\n", f, NR, c, c, "\047\047"
          bad = 1
        }
      }
      for (j = 1; j <= m; j++) {
        if (C[j] != "" && $0 ~ "(^|[^A-Za-z0-9_])" C[j] "([^A-Za-z0-9_]|$)" && $0 !~ "^const " C[j] && !marked) {
          printf "%s:%d: %s carries a wide column; mark this read // wide-text: single-row\n", f, NR, C[j]
          bad = 1
        }
      }
    }
    END { exit bad }
  ' "$f" || status=1
done
exit $status
