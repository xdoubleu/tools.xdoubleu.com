#!/usr/bin/env bash
# Hexagonal apps: adapters
# (apps/<app>/{connect,mcp,http}) call services and never import the app's
# internal/repositories, and an app's root package imports it only in app.go,
# where the wiring lives. depguard cannot glob an import path, so this covers
# every app, including a new one. mcp/ packages also never import a connect
# package: tools call services and map to DTOs themselves. Test files are exempt.
set -euo pipefail

#
# An app that has moved to apps/<app>/api is also held to these: it imports no
# other app (apps/internal is shared), nothing under internal/ imports inbound/,
# services/ and domain/ never import outbound/,
# and inbound/ and the root package never import an outbound/ package (app.go
# wires them).

# Paths below are relative to the repo root.
cd "$(dirname "$0")/.."

status=0
for app in apps/*/; do
  app=${app%/}
  repos="tools.xdoubleu.com/$app/internal/repositories"
  files=()
  for dir in connect mcp http; do
    [ -d "$app/$dir" ] || continue
    while IFS= read -r f; do files+=("$f"); done < <(find "$app/$dir" -name '*.go' ! -name '*_test.go')
  done
  while IFS= read -r f; do
    [ "$(basename "$f")" = app.go ] || files+=("$f")
  done < <(find "$app" -maxdepth 1 -name '*.go' ! -name '*_test.go')
  for f in "${files[@]+"${files[@]}"}"; do
    if grep -qE "\"$repos(/[^\"]*)?\"" "$f"; then
      echo "$f: imports $app/internal/repositories; go through a service (app.go may wire repositories)"
      status=1
    fi
  done
done

forbid() { # forbid <file> <import path regex> <message>
  if grep -qE "\"tools\.xdoubleu\.com/$2(/[^\"]*)?\"" "$1"; then
    echo "$1: $3"
    status=1
  fi
}

for api in apps/*/api; do
  [ -d "$api" ] || continue
  app=${api%/api}
  name=${app#apps/}
  while IFS= read -r f; do
    for other in apps/*/; do
      other=${other#apps/}
      other=${other%/}
      if [ "$other" != "$name" ] && [ "$other" != internal ]; then
        forbid "$f" "apps/$other" "imports the $other app; apps never import each other"
      fi
    done
    case $f in
    "$api"/internal/*)
      forbid "$f" "$api/inbound" "internal/ never imports inbound/"
      case $f in
      */services/* | */domain/*)
        forbid "$f" "$api/internal/([a-z]+/)?outbound" "services and domain never import outbound"
        ;;
      esac
      ;;
    "$api"/inbound/*) forbid "$f" "$api/internal/([a-z]+/)?outbound" "inbound calls services, never outbound" ;;
    "$api"/app.go) ;;
    "$api"/*/*) ;;
    *) forbid "$f" "$api/internal/([a-z]+/)?outbound" "only app.go wires outbound packages" ;;
    esac
  done < <(find "$api" -name '*.go' ! -name '*_test.go')
done

# MCP adapters (apps and platform modules) never import a connect package.
while IFS= read -r f; do
  if grep -qE '"tools\.xdoubleu\.com/[^"]*/(connect|inbound/rpc)"' "$f"; then
    echo "$f: imports a connect package; call a service and map to the DTO"
    status=1
  fi
done < <(find apps internal/platform -path '*/mcp/*' -name '*.go' ! -name '*_test.go')
exit $status
