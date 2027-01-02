#!/usr/bin/env bash
# Creates a service's database and its owner in the shared Postgres if they are
# missing, and sets the owner's password. Whatever the admin still owns in the
# database moves to that owner, so a service that used to sign in as the admin
# can switch, and switch back. Safe to run on every deploy, also while the
# service runs.
# Usage: DB_PASSWORD=... scripts/infra/ensure_service_database.sh user@host name [database]
set -euo pipefail
host=$1 name=$2 db=${3:-$2}
for id in "$name" "$db"; do
	[[ $id =~ ^[a-z_]+$ ]] || { echo "invalid name: $id" >&2; exit 1; }
done
# Letters and digits only: it also goes into a connection URL.
[[ ${DB_PASSWORD:-} =~ ^[A-Za-z0-9]{24,}$ ]] || { echo "DB_PASSWORD for $name is missing or not 24+ letters and digits" >&2; exit 1; }

ssh "$host" docker exec -i postgres-postgres-1 psql -U postgres -q -v ON_ERROR_STOP=1 <<SQL
select 'create role $name' where not exists (select from pg_roles where rolname = '$name') \gexec
alter role $name login password '$DB_PASSWORD';
select 'create database $db owner $name' where not exists (select from pg_database where datname = '$db') \gexec
alter database $db owner to $name;
revoke connect on database $db from public;
\connect $db
-- Each change waits for running queries and blocks new ones meanwhile: give up
-- instead of holding up the live service. The next run continues where this stopped.
set lock_timeout = '10s';
-- Not "reassign owned": Postgres refuses it for its first admin. Extensions keep
-- their owner, and a sequence of a column follows its table.
with admin_owned (kind, name) as (
	select 'schema', quote_ident(nspname) from pg_namespace
	where nspowner = 'postgres'::regrole and nspname !~ '^pg_' and nspname <> 'information_schema'
	union all
	select case relkind when 'v' then 'view' when 'm' then 'materialized view' when 'S' then 'sequence'
		when 'f' then 'foreign table' when 'c' then 'type' else 'table' end, format('%I.%I', nspname, relname)
	from pg_class c join pg_namespace n on n.oid = relnamespace
	where relowner = 'postgres'::regrole and relkind in ('r', 'p', 'v', 'm', 'S', 'f', 'c')
		and nspname !~ '^pg_' and nspname <> 'information_schema'
		and not exists (select from pg_depend where classid = 'pg_class'::regclass and objid = c.oid
			and (deptype = 'e' or relkind = 'S' and deptype in ('a', 'i')))
	union all
	select 'routine', p.oid::regprocedure::text
	from pg_proc p join pg_namespace n on n.oid = pronamespace
	where proowner = 'postgres'::regrole and nspname !~ '^pg_' and nspname <> 'information_schema'
		and not exists (select from pg_depend where classid = 'pg_proc'::regclass and objid = p.oid and deptype = 'e')
	union all
	select 'type', format('%I.%I', nspname, typname)
	from pg_type t join pg_namespace n on n.oid = typnamespace
	where typowner = 'postgres'::regrole and typtype in ('d', 'e', 'r') and nspname !~ '^pg_' and nspname <> 'information_schema'
		and not exists (select from pg_depend where classid = 'pg_type'::regclass and objid = t.oid and deptype = 'e')
)
select format('alter %s %s owner to $name', kind, name) from admin_owned \gexec
SQL
