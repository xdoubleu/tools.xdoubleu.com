#!/usr/bin/env bash
# Copies the legacy factory board into the Todos Factory board, on the server,
# once. It reads the old database's factory schema, never changes the old
# database, and does all of it in one transaction on the Todos database. Once
# it has run, running it again does nothing.
# Usage: scripts/migrate_factory_board.sh user@host
set -euo pipefail

usage() {
	echo "usage: $0 user@host" >&2
	exit 1
}
[ $# -eq 1 ] || usage
host=$1
dir=$(dirname "$0")

# Runs inside the database's container, so the data never leaves the server.
{
	printf 'old=%q\nnew=%q\nmarker=%q\n' \
		"${OLD_DB:-postgres}" "${NEW_DB:-todos}" factory_board_v1
	cat "$dir/migrate_factory_board.remote.sh"
} | ssh "$host" docker exec -i postgres-postgres-1 bash -s
