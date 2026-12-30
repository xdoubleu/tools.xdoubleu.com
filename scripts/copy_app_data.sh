#!/usr/bin/env bash
# Copies the data of Games, Movies, Feeds, Books, Learning paths, Taste or Food from the
# old database to the app's own, before the app's first start there. It copies everything in one
# transaction or nothing, and never changes the old database. Stop what writes the
# old data first. Once it has copied, running it again does nothing.
# KEEP_UNLINKED=1 also copies what belongs to accounts without Pocket ID, under
# their old ID. cmd/api/copy_app_data_test.go tests it.
# Usage: scripts/copy_app_data.sh user@host games|movies|feeds|books|learningpaths|taste|food
set -euo pipefail

usage() {
	echo "usage: $0 user@host games|movies|feeds|books|learningpaths|taste|food" >&2
	exit 1
}
[ $# -eq 2 ] || usage
host=$1 app=$2
family_tables=''
dir=$(dirname "$0")
case $app in
games | feeds | books | learningpaths) schemas=$app ;;
taste) schemas='taste podcasts' ;;
movies) schemas=movies ;;
food) schemas='recipes mealplans shoppinglist' ;;
*) usage ;;
esac
case $app in
movies | taste | food) family_tables=$(cat "$dir/../platform/api/family/tables.sql") ;;
esac

# Runs inside the database's container, so the data never leaves the server.
{
	printf '%s=%q\n' app "$app" schemas "$schemas" \
		old "${OLD_DB:-postgres}" new "${NEW_DB:-$app}" \
		family_db "${FAMILY_DB:-family}" keep "${KEEP_UNLINKED:-0}" \
		family_tables "$family_tables"
	cat "$dir/copy_app_data.remote.sh"
} | ssh "$host" docker exec -i postgres-postgres-1 bash -s
