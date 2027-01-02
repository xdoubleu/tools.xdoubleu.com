#!/usr/bin/env bash
# A goroutine an app starts outlives the request unless something waits for it,
# so request work goes through Base.Background.Go (drained on SIGTERM, panics
# recovered). A bare `go` statement under apps/ needs a `// goroutine: <why>`
# comment on the line above saying what waits for it. Test files are exempt.
set -euo pipefail
cd "$(dirname "$0")/../.."

status=0
while IFS= read -r f; do
  awk -v f="$f" '
    /^[ \t]*go[ \t]/ && prev !~ /\/\/ goroutine: [^ ]/ {
      printf "%s:%d: bare go statement; use Base.Background.Go or add // goroutine: <what waits for it>\n", f, NR
      bad = 1
    }
    { prev = $0 }
    END { exit bad }
  ' "$f" || status=1
done < <(find apps -name '*.go' ! -name '*_test.go')
exit $status
