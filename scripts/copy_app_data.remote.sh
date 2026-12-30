# The part of copy_app_data.sh that runs where the database is. It gets app,
# schemas, old, new, family_db, keep and family_tables from there.
set -euo pipefail
: "${app:?}" "${schemas:?}" "${old:?}" "${new:?}" "${family_db:?}" "${keep:?}"

die() {
	echo "$1 Nothing was copied." >&2
	exit 1
}

# An error must not show the row it is about.
sql() {
	psql -U postgres -X -q -At -v ON_ERROR_STOP=1 -v VERBOSITY=terse \
		-v SHOW_CONTEXT=never "$@"
}
ask() { sql -d "$1" -c "$2" </dev/null; }

# A COPY of the result of a query on a database, to paste into a session.
rows() {
	printf 'copy %s from stdin;\n' "$2"
	ask "$1" "copy ($3) to stdout"
	printf '\\.\n'
}

dump() { pg_dump -U postgres -d "$old" --no-owner --no-privileges "$@" </dev/null; }

# Everything for one transaction on the new database. When any part fails, this
# stops before the commit.
copy() {
	local tables="schemaname = any(string_to_array('$schemas', ' '))" s flags=()
	for s in $schemas; do flags+=(-n "$s"); done
	if [ -n "$family_tables" ]; then
		tables="$tables or schemaname = 'global'
			and tablename in ('families', 'family_members')"
	fi

	echo 'begin;'
	cat <<-SQL
		create temp table counts (name text, n bigint) on commit drop;
		create temp table links (user_id text primary key, subject text)
			on commit drop;
		create temp table new_members (user_id text, family_id uuid)
			on commit drop;
	SQL
	# First, so that a row made during the copy shows as a difference.
	rows "$old" pg_temp.counts "
		select format('%I.%I', schemaname, tablename), (xpath('/row/n/text()',
			query_to_xml(format('select count(*) as n from %I.%I',
				schemaname, tablename), false, true, '')))[1]::text
		from pg_tables where $tables order by 1"
	rows "$old" pg_temp.links \
		'select user_id, subject from auth.pocket_id_links'
	if { [ "$app" = movies ] || [ "$app" = taste ]; } &&
		[ "$(ask postgres "select count(*) from pg_database
			where datname = '$family_db'")" = 1 ]; then
		rows "$family_db" pg_temp.new_members \
			'select user_id, family_id from family.members'
	fi

	echo "set local role \"$owner\";"
	dump "${flags[@]}"
	if [ -n "$family_tables" ]; then
		printf '%s\n' "$family_tables"
		dump --data-only -t global.families -t global.family_members
	fi
	# The dumps turned notices off; the counts are notices.
	echo 'reset role;'
	echo 'set local client_min_messages = notice;'
	# The rewrite below changes both ends of a foreign key, and no timestamps.
	echo 'set local session_replication_role = replica;'
	printf "select set_config('copy.%s', '%s', true);\n" \
		app "$app" keep "$keep" schemas "$schemas"
	cat <<'SQL'
do $$
declare
	r record;
	n bigint;
	unlinked bigint := 0;
begin
	for r in select name, counts.n as old from pg_temp.counts order by name loop
		execute format('select count(*) from %s', r.name) into n;
		if n <> r.old then
			raise exception '%: % rows in the old database, % copied',
				r.name, r.old, n;
		end if;
		raise notice '%: %', r.name, n;
	end loop;

	-- Every column that holds a person. Pocket ID knows them by another ID.
	for r in
		select format('%I.%I', table_schema, table_name) as tbl,
			format('%I', column_name) as col
		from information_schema.columns
		where (column_name in ('user_id', 'owner_user_id')
				or table_schema = 'taste' and column_name = 'subject')
			and data_type in ('text', 'character varying')
			and (table_schema = any(
					string_to_array(current_setting('copy.schemas'), ' '))
				or table_schema = 'global' and table_name = 'family_members')
		order by 1
	loop
		execute format($q$
			select count(*) from %s t where t.%s not like 'family:%%'
				and not exists (select from pg_temp.links l
					where l.user_id = t.%s)
		$q$, r.tbl, r.col, r.col) into n;
		if n > 0 then
			raise notice '%: % rows of an account without Pocket ID', r.tbl, n;
			-- Being in a family is no data of the app: that stops nothing.
			if r.tbl <> 'global.family_members' then
				unlinked := unlinked + n;
			end if;
		end if;
		execute format(
			'update %s t set %s = l.subject from pg_temp.links l
			where t.%s = l.user_id', r.tbl, r.col, r.col);
	end loop;
	if unlinked > 0 and current_setting('copy.keep') <> '1' then
		raise exception
			'% rows belong to an account that isn''t linked to Pocket ID',
			unlinked;
	end if;

	-- Wherever it is: an old ID that is left is data its owner can't see.
	for r in select name from pg_temp.counts order by name loop
		execute format('select count(*) from %s t where exists (
			select from pg_temp.links l where l.user_id <> l.subject
				and strpos(t::text, l.user_id) > 0)', r.name) into n;
		if n > 0 then
			raise exception '%: % rows still have an old ID', r.name, n;
		end if;
	end loop;
end $$;
SQL
	if [ "$app" = movies ]; then shared_lists; fi
	if [ "$app" = taste ]; then taste_shared_lists; fi
	for s in $schemas; do
		echo "comment on schema $s is 'copied from tools.xdoubleu.com';"
	done
	echo 'commit;'
}

# A shared list is kept under its family's ID. Family made families of its own, so
# the list moves to the one its people are in there.
shared_lists() {
	cat <<'SQL'
do $$
declare
	f record;
	found uuid;
begin
	for f in
		select distinct substr(user_id, 8)::uuid as id
		from movies.user_titles where user_id like 'family:%'
	loop
		if not exists (select from global.family_members where family_id = f.id)
		then
			raise notice 'a shared list of an empty family stays unseen';
			continue;
		end if;
		select case when count(n.user_id) = count(*)
			and count(distinct n.family_id) = 1
			then min(n.family_id::text)::uuid end
		into found
		from global.family_members m
		left join pg_temp.new_members n using (user_id)
		where m.family_id = f.id;
		if found is null then
			raise exception 'the people of a shared list are not together in '
				'Family yet: each of them opens Family, and joins there';
		end if;
		insert into global.families (id) values (found) on conflict do nothing;
		update global.family_members set family_id = found where family_id = f.id;
		update movies.user_titles set user_id = 'family:' || found
		where user_id = 'family:' || f.id;
	end loop;
end $$;
SQL
}

# Taste keeps a family's shared profile and verdicts under its family's ID too.
taste_shared_lists() {
	cat <<'SQL'
do $$
declare
	f record;
	found uuid;
begin
	for f in
		select distinct substr(id, 8)::uuid as id from (
			select user_id as id from taste.profiles where user_id like 'family:%'
			union all
			select user_id from taste.recommendations where user_id like 'family:%'
			union all
			select user_id from taste.preferences where user_id like 'family:%'
			union all
			select subject from taste.backlog_verdicts where subject like 'family:%'
		) shared
	loop
		if not exists (select from global.family_members where family_id = f.id)
		then
			raise notice 'a shared taste of an empty family stays unseen';
			continue;
		end if;
		select case when count(n.user_id) = count(*)
			and count(distinct n.family_id) = 1
			then min(n.family_id::text)::uuid end
		into found
		from global.family_members m
		left join pg_temp.new_members n using (user_id)
		where m.family_id = f.id;
		if found is null then
			raise exception 'the people of a shared taste are not together in '
				'Family yet: each of them opens Family, and joins there';
		end if;
		insert into global.families (id) values (found) on conflict do nothing;
		update global.family_members set family_id = found where family_id = f.id;
		update taste.profiles set user_id = 'family:' || found
		where user_id = 'family:' || f.id;
		update taste.recommendations set user_id = 'family:' || found
		where user_id = 'family:' || f.id;
		update taste.preferences set user_id = 'family:' || found
		where user_id = 'family:' || f.id;
		update taste.backlog_verdicts set subject = 'family:' || found
		where subject = 'family:' || f.id;
	end loop;
end $$;
SQL
}

[ "$(ask postgres "select count(*) from pg_database where datname = '$new'")" = 1 ] ||
	die "There is no database $new."
first=${schemas%% *}
copied=$(ask "$new" "select coalesce(obj_description(
	to_regnamespace('$first'), 'pg_namespace') like 'copied%', false)")
if [ "$copied" = t ]; then
	echo "$app was copied before: nothing to do"
	exit 0
fi
[ "$(ask "$new" "select count(*) from pg_namespace
	where nspname = any(string_to_array('$schemas', ' '))")" = 0 ] ||
	die "$app already started on the database $new."
owner=$(ask postgres "select pg_get_userbyid(datdba) from pg_database
	where datname = '$new'")

copy | sql -d "$new" >/dev/null
echo "$app copied"
