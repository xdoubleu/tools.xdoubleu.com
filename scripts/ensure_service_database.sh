#!/usr/bin/env bash
# Creates a service's database and its owner in the shared Postgres if they are
# missing, and sets the owner's password. Safe to run on every deploy.
# Usage: DB_PASSWORD=... scripts/ensure_service_database.sh user@host name
set -euo pipefail
host=$1 name=$2
[[ $name =~ ^[a-z_]+$ ]] || { echo "invalid database name: $name" >&2; exit 1; }
# Letters and digits only: it also goes into a connection URL.
[[ ${DB_PASSWORD:-} =~ ^[A-Za-z0-9]{24,}$ ]] || { echo "DB_PASSWORD for $name is missing or not 24+ letters and digits" >&2; exit 1; }

ssh "$host" docker exec -i postgres-postgres-1 psql -U postgres -q -v ON_ERROR_STOP=1 <<SQL
select 'create role $name' where not exists (select from pg_roles where rolname = '$name') \gexec
alter role $name login password '$DB_PASSWORD';
select 'create database $name owner $name' where not exists (select from pg_database where datname = '$name') \gexec
revoke connect on database $name from public;
SQL
