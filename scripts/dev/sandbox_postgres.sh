#!/usr/bin/env bash
# Starts a throwaway Postgres on 127.0.0.1:5432 for the api tests in a job sandbox
# (no Docker, no root, no running cluster). Trust auth matches DB_DSN's default.
set -euo pipefail

BIN=$(ls -d /usr/lib/postgresql/*/bin 2>/dev/null | sort -V | tail -1 || true)
[ -n "$BIN" ] || BIN=$(dirname "$(command -v pg_ctl)")
DATA=${PGDATA:-/tmp/pgdata}

pg_isready -q -h 127.0.0.1 && exit 0
[ -d "$DATA" ] || "$BIN/initdb" -D "$DATA" -A trust -E UTF8 --locale=C.UTF-8 -U postgres >/dev/null
# Detached (own session, no tty/stdin) so the server never ties up the caller's pty.
# macOS has no setsid.
detach=$(command -v setsid || true)
$detach "$BIN/pg_ctl" -D "$DATA" -w -l "$DATA/server.log" \
  -o "-k /tmp -c listen_addresses=127.0.0.1 -c fsync=off -c timezone=UTC \
      -c max_connections=300" start </dev/null >/dev/null 2>&1
pg_isready -h 127.0.0.1
