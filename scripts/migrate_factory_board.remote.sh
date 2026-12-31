# The part of migrate_factory_board.sh that runs where the database is. It gets
# old, new and marker from there.
set -euo pipefail
: "${old:?}" "${new:?}" "${marker:?}"

die() {
	echo "$1 Nothing was copied." >&2
	exit 1
}

for id in "$old" "$new"; do
	[[ $id =~ ^[a-z_][a-z0-9_]*$ ]] || die "Invalid database name: $id."
done
[[ $marker =~ ^[a-z0-9_]+$ ]] || die "Invalid migration marker: $marker."

# An error must not show the row it is about.
sql() {
	psql -U postgres -X -q -At -v ON_ERROR_STOP=1 -v VERBOSITY=terse \
		-v SHOW_CONTEXT=never "$@"
}
ask() { sql -d "$1" -c "$2" </dev/null; }

dump() { pg_dump -U postgres -d "$old" --no-owner --no-privileges "$@" </dev/null; }

# Everything for one transaction on the new database. When any part fails, this
# stops before the commit and the temporary schema and rows are rolled back.
copy() {
	echo 'begin;'
	echo "set local role \"$owner\";"
	dump -n factory
	echo 'set local time zone '\''UTC'\'';'
	cat <<'SQL'
do $migrate$
declare
	board_owner constant text := 'system:factory';
	board_project constant uuid :=
		'f0000000-0000-4000-8000-000000000001';
	board_hook constant uuid :=
		'f0000000-0000-4000-8000-000000000201';
	r record;
	w factory.task_wait%rowtype;
	sig record;
	pr record;
	j factory.jobs%rowtype;
	section_name text;
	section_id uuid;
	mapped_priority int;
	title text;
	description text;
	lines text[];
	parts text[];
	labels text[];
	label_name text;
	label_id uuid;
	n bigint;
begin
	if not exists (
		select from todos.projects
		where id = board_project and owner_user_id = board_owner
	) then
		raise exception 'the Todos Factory project is not seeded';
	end if;
	if (
		select count(*) from todos.sections
		where project_id = board_project and owner_user_id = board_owner
			and (id, name) in (
				('f0000000-0000-4000-8000-000000000101', 'Backlog'),
				('f0000000-0000-4000-8000-000000000102', 'Ready'),
				('f0000000-0000-4000-8000-000000000103', 'In progress'),
				('f0000000-0000-4000-8000-000000000104', 'In review'),
				('f0000000-0000-4000-8000-000000000105', 'Needs you'),
				('f0000000-0000-4000-8000-000000000106', 'Testing'),
				('f0000000-0000-4000-8000-000000000107', 'Done')
			)
	) <> 7 then
		raise exception 'the Todos Factory sections are not seeded';
	end if;
	if not exists (
		select from todos.webhooks
		where id = board_hook and project_id = board_project
			and owner_user_id = board_owner
	) then
		raise exception 'the Todos Factory board hook is not seeded';
	end if;
	if exists (
		select from todos.tasks as t
		join factory.tasks as f on f.id = t.id
	) then
		raise exception 'a legacy factory card UUID already exists in Todos';
	end if;
	if exists (
		select from todos.tasks as t
		join factory.tasks as f on f.id::text = t.external_id
		where t.webhook_id = board_hook
	) then
		raise exception 'a legacy factory card externalId already exists in Todos';
	end if;
	if exists (
		select from todos.comments as c
		join factory.task_comments as f on f.id = c.id
	) then
		raise exception 'a legacy factory comment UUID already exists in Todos';
	end if;

	for r in
		select t.*, rp.owner as repo_owner, rp.name as repo_name
		from factory.tasks as t
		left join factory.repos as rp on rp.id = t.repo_id
		order by t.number, t.id
	loop
		w := null;
		select * into w from factory.task_wait where task_id = r.id;

		case r.status
		when 'backlog' then section_name := 'Backlog';
		when 'ready' then section_name := 'Ready';
		when 'in_progress' then section_name := 'In progress';
		when 'in_review' then section_name := 'In review';
		when 'needs_you' then section_name := 'Needs you';
		when 'testing' then section_name := 'Testing';
		when 'done' then section_name := 'Done';
		when 'waiting' then
			if w.task_id is null then
				section_name := 'Backlog';
			elsif w.kind = 'pull_request' then
				section_name := 'In review';
			elsif w.kind = 'owner' then
				section_name := 'Needs you';
			elsif w.set_by in ('system:waiting', 'system:job-image') then
				section_name := 'In progress';
			else
				section_name := 'Ready';
			end if;
		else
			raise exception 'unknown legacy task status in factory.tasks';
		end case;

		select id into section_id from todos.sections
		where project_id = board_project and owner_user_id = board_owner
			and name = section_name;
		if section_id is null then
			raise exception 'the Todos Factory section is missing';
		end if;

		mapped_priority := case r.priority
			when 'p0' then 4
			when 'p1' then 3
			when 'p2' then 2
		end;
		if mapped_priority is null then
			raise exception 'unknown legacy task priority in factory.tasks';
		end if;

		select coalesce(array_agg(name order by key), '{}') into labels from (
			select distinct on (lower(btrim(label)))
				btrim(label) as name, lower(btrim(label)) as key
			from unnest(r.labels) as label
			where btrim(label) <> ''
			order by lower(btrim(label)), btrim(label)
		) as normalized;

		lines := array[
			'---',
			format('Legacy factory card T-%s (externalId %s)',
				coalesce(r.number::text, '?'), r.id),
			format('Old status: %s -> Todos section: %s',
				r.status, section_name),
			format('Old priority: %s -> Todos priority: %s',
				r.priority, mapped_priority),
			'Created: ' || to_char(
				r.created_at at time zone 'UTC',
				'YYYY-MM-DD"T"HH24:MI:SS"Z"')
		];
		if coalesce(r.created_by, '') <> '' then
			lines := array_append(lines, 'Created by: ' || r.created_by);
		end if;
		lines := array_append(lines, 'Updated: ' || to_char(
			r.updated_at at time zone 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'));
		if coalesce(r.body_edited_by, '') <> '' then
			lines := array_append(lines,
				'Body edited by: ' || r.body_edited_by);
		end if;
		if coalesce(r.body_edited_channel, '') <> '' then
			lines := array_append(lines,
				'Body edited channel: ' || r.body_edited_channel);
		end if;
		if coalesce(r.repo_owner, '') <> '' or coalesce(r.repo_name, '') <> ''
		then
			lines := array_append(lines, format('Repo: %s/%s',
				coalesce(r.repo_owner, ''), coalesce(r.repo_name, '')));
		end if;
		if coalesce(r.pickup_blocked, '') <> '' then
			lines := array_append(lines,
				'Pickup blocked: ' || r.pickup_blocked);
		end if;
		if coalesce(r.merge_sha, '') <> '' then
			lines := array_append(lines, 'Merge sha: ' || r.merge_sha);
		end if;
		if coalesce(r.reporter_id, '') <> '' then
			lines := array_append(lines, 'Reporter: ' || r.reporter_id);
		end if;
		if r.reporter_notified_at is not null then
			lines := array_append(lines, 'Reporter notified at: ' || to_char(
				r.reporter_notified_at at time zone 'UTC',
				'YYYY-MM-DD"T"HH24:MI:SS"Z"'));
		end if;

		if w.task_id is not null then
			lines := array_append(lines, 'Legacy wait:');
			lines := array_append(lines, '  wait.kind: ' || w.kind);
			if cardinality(w.task_numbers) > 0 then
				lines := array_append(lines, '  wait.task numbers: '
					|| to_jsonb(w.task_numbers)::text);
			end if;
			if coalesce(w.text, '') <> '' then
				lines := array_append(lines, '  wait.text: ' || w.text);
			end if;
			if w.review_at is not null then
				lines := array_append(lines, '  wait.review at: ' || to_char(
					w.review_at at time zone 'UTC',
					'YYYY-MM-DD"T"HH24:MI:SS"Z"'));
			end if;
			lines := array_append(lines, '  wait.set by: ' || w.set_by);
			lines := array_append(lines, '  wait.set at: ' || to_char(
				w.set_at at time zone 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'));
			if coalesce(w.pr_url, '') <> '' then
				lines := array_append(lines, '  wait.PR url: ' || w.pr_url);
			end if;
			if coalesce(w.branch, '') <> '' then
				lines := array_append(lines, '  wait.branch: ' || w.branch);
			end if;
			if coalesce(w.head_sha, '') <> '' then
				lines := array_append(lines, '  wait.head sha: ' || w.head_sha);
			end if;
			lines := array_append(lines,
				'  wait.resume count: ' || w.resume_count);
			if w.parked_at is not null then
				lines := array_append(lines, '  wait.parked at: ' || to_char(
					w.parked_at at time zone 'UTC',
					'YYYY-MM-DD"T"HH24:MI:SS"Z"'));
			end if;
		end if;

		select count(*) into n from factory.task_signals
		where task_id = r.id;
		if n > 0 then
			lines := array_append(lines, format('Legacy signals (%s):', n));
			for sig in
				select * from factory.task_signals
				where task_id = r.id order by created_at, id
			loop
				parts := array[]::text[];
				parts := array_append(parts, 'source=' || sig.source);
				if coalesce(sig.external_id, '') <> '' then
					parts := array_append(parts,
						'externalId=' || sig.external_id);
				end if;
				if coalesce(sig.url, '') <> '' then
					parts := array_append(parts, 'url=' || sig.url);
				end if;
				if coalesce(sig.state, '') <> '' then
					parts := array_append(parts, 'state=' || sig.state);
				end if;
				if sig.closed_at is not null then
					parts := array_append(parts, 'closedAt=' || to_char(
						sig.closed_at at time zone 'UTC',
						'YYYY-MM-DD"T"HH24:MI:SS"Z"'));
				end if;
				if coalesce(sig.closed_reason, '') <> '' then
					parts := array_append(parts,
						'closedReason=' || sig.closed_reason);
				end if;
				parts := array_append(parts, 'createdAt=' || to_char(
					sig.created_at at time zone 'UTC',
					'YYYY-MM-DD"T"HH24:MI:SS"Z"'));
				parts := array_append(parts, 'updatedAt=' || to_char(
					sig.updated_at at time zone 'UTC',
					'YYYY-MM-DD"T"HH24:MI:SS"Z"'));
				lines := array_append(lines, '- ' || array_to_string(
					parts, ' '));
			end loop;
		end if;

		select count(*) into n from factory.linked_pull_requests
		where task_id = r.id;
		if n > 0 then
			lines := array_append(lines,
				format('Legacy linked pull requests (%s):', n));
			for pr in
				select * from factory.linked_pull_requests
				where task_id = r.id order by url
			loop
				parts := array[]::text[];
				if coalesce(pr.state, '') <> '' then
					parts := array_append(parts, 'state=' || pr.state);
				end if;
				if coalesce(pr.ci, '') <> '' then
					parts := array_append(parts, 'ci=' || pr.ci);
				end if;
				if coalesce(pr.review, '') <> '' then
					parts := array_append(parts, 'review=' || pr.review);
				end if;
				if coalesce(pr.mergeable, '') <> '' then
					parts := array_append(parts,
						'mergeable=' || pr.mergeable);
				end if;
				if pr.unmergeable_since is not null then
					parts := array_append(parts,
						'unmergeableSince=' || to_char(
							pr.unmergeable_since at time zone 'UTC',
							'YYYY-MM-DD"T"HH24:MI:SS"Z"'));
				end if;
				parts := array_append(parts, 'checkedAt=' || to_char(
					pr.checked_at at time zone 'UTC',
					'YYYY-MM-DD"T"HH24:MI:SS"Z"'));
				lines := array_append(lines, '- ' || pr.url || case
					when cardinality(parts) = 0 then ''
					else ' (' || array_to_string(parts, ' ') || ')'
				end);
			end loop;
		end if;

		select count(*) into n from factory.jobs where task_id = r.id;
		if n > 0 then
			lines := array_append(lines, format('Legacy jobs (%s):', n));
			for j in
				select * from factory.jobs
				where task_id = r.id order by created_at, id
			loop
				parts := array[]::text[];
				parts := array_append(parts, 'id=' || j.id);
				parts := array_append(parts, 'status=' || j.status);
				if coalesce(j.branch, '') <> '' then
					parts := array_append(parts, 'branch=' || j.branch);
				end if;
				if coalesce(j.pr_url, '') <> '' then
					parts := array_append(parts, 'prUrl=' || j.pr_url);
				end if;
				if coalesce(j.pr_state, '') <> '' then
					parts := array_append(parts, 'prState=' || j.pr_state);
				end if;
				if coalesce(j.pr_ci, '') <> '' then
					parts := array_append(parts, 'prCi=' || j.pr_ci);
				end if;
				if coalesce(j.pr_review, '') <> '' then
					parts := array_append(parts,
						'prReview=' || j.pr_review);
				end if;
				if coalesce(j.outcome, '') <> '' then
					parts := array_append(parts, 'outcome=' || j.outcome);
				end if;
				if coalesce(j.created_by, '') <> '' then
					parts := array_append(parts,
						'createdBy=' || j.created_by);
				end if;
				if j.created_at is not null then
					parts := array_append(parts, 'createdAt=' || to_char(
						j.created_at at time zone 'UTC',
						'YYYY-MM-DD"T"HH24:MI:SS"Z"'));
				end if;
				if j.started_at is not null then
					parts := array_append(parts, 'startedAt=' || to_char(
						j.started_at at time zone 'UTC',
						'YYYY-MM-DD"T"HH24:MI:SS"Z"'));
				end if;
				if j.finished_at is not null then
					parts := array_append(parts, 'finishedAt=' || to_char(
						j.finished_at at time zone 'UTC',
						'YYYY-MM-DD"T"HH24:MI:SS"Z"'));
				end if;
				if coalesce(j.harness, '') <> '' then
					parts := array_append(parts, 'harness=' || j.harness);
				end if;
				if coalesce(j.model, '') <> '' then
					parts := array_append(parts, 'model=' || j.model);
				end if;
				if coalesce(j.finished_harness, '') <> '' then
					parts := array_append(parts,
						'finishedHarness=' || j.finished_harness);
				end if;
				if coalesce(j.finished_model, '') <> '' then
					parts := array_append(parts,
						'finishedModel=' || j.finished_model);
				end if;
				if j.parent_job_id is not null then
					parts := array_append(parts,
						'parentJobId=' || j.parent_job_id);
				end if;
				if j.limited then
					parts := array_append(parts, 'limited=true');
				end if;
				if coalesce(j.routine, '') <> '' then
					parts := array_append(parts, 'routine=' || j.routine);
				end if;
				if coalesce(j.alert_key, '') <> '' then
					parts := array_append(parts, 'alertKey=' || j.alert_key);
				end if;
				lines := array_append(lines, '- ' || array_to_string(
					parts, ' '));
			end loop;
		end if;

		title := r.title;
		if btrim(coalesce(title, '')) = '' then
			title := format('Legacy factory card T-%s',
				coalesce(r.number::text, '?'));
		end if;
		description := case
			when coalesce(r.body, '') = '' then ''
			else r.body || E'\n\n'
		end || array_to_string(lines, E'\n');

		insert into todos.tasks (
			id, owner_user_id, project_id, title, description, priority,
			completed_at, created_at, updated_at, section_id, webhook_id,
			external_id
		) values (
			r.id, board_owner, board_project, title, description,
			mapped_priority,
			case when r.status = 'done' then r.updated_at else null end,
			r.created_at, r.updated_at, section_id, board_hook, r.id::text
		);

		foreach label_name in array labels loop
			insert into todos.labels (owner_user_id, name)
			values (board_owner, label_name)
			on conflict (owner_user_id, lower(name)) do nothing;
			select id into label_id from todos.labels
			where owner_user_id = board_owner
				and lower(name) = lower(label_name);
			insert into todos.task_labels (task_id, label_id)
			values (r.id, label_id)
			on conflict do nothing;
		end loop;

		insert into todos.comments (
			id, owner_user_id, task_id, author, body, created_at
		)
		select c.id, board_owner, c.task_id, c.author, c.body, c.created_at
		from factory.task_comments as c
		where c.task_id = r.id;
	end loop;

	if (
		select count(*) from todos.tasks as t
		join factory.tasks as f on f.id = t.id
		where t.owner_user_id = board_owner
			and t.project_id = board_project
	) <> (select count(*) from factory.tasks) then
		raise exception 'task count differs after migrating the factory board';
	end if;
	if (
		select count(*) from todos.comments as c
		join factory.task_comments as f on f.id = c.id
		where c.owner_user_id = board_owner and c.task_id = f.task_id
	) <> (select count(*) from factory.task_comments) then
		raise exception
			'comment count differs after migrating the factory board';
	end if;
	if (
		select count(*) from todos.task_labels as tl
		join todos.tasks as t on t.id = tl.task_id
		join factory.tasks as f on f.id = t.id
		where t.owner_user_id = board_owner
	) <> (
		select count(*) from (
			select distinct t.id, lower(btrim(label))
			from factory.tasks as t
			cross join lateral unnest(t.labels) as label
			where btrim(label) <> ''
		) as expected
	) then
		raise exception
			'label count differs after migrating the factory board';
	end if;
end $migrate$;
SQL
	echo 'drop schema factory cascade;'
	cat <<'SQL'
create table if not exists todos.legacy_migrations (
	name text primary key,
	migrated_at timestamptz not null default now()
);
SQL
	printf "insert into todos.legacy_migrations (name) values ('%s')" "$marker"
	printf ' on conflict (name) do nothing;\n'
	echo 'commit;'
}

[ "$(ask postgres "select count(*) from pg_database where datname = '$old'")" = 1 ] ||
	die "There is no database $old."
[ "$(ask postgres "select count(*) from pg_database where datname = '$new'")" = 1 ] ||
	die "There is no database $new."

migrated=f
if [ "$(ask "$new" "select to_regclass('todos.legacy_migrations') is not null")" = t ]; then
	migrated=$(ask "$new" "select exists (select from todos.legacy_migrations
		where name = '$marker')")
fi
if [ "$migrated" = t ]; then
	echo 'factory board was migrated before: nothing to do'
	exit 0
fi

[ "$(ask "$old" "select count(*) from pg_tables where schemaname = 'factory'
	and tablename in ('tasks', 'task_comments', 'task_signals', 'task_wait',
	'linked_pull_requests', 'jobs', 'repos')")" = 7 ] ||
	die "The legacy factory schema in $old is missing or incomplete."
[ "$(ask "$new" "select count(*) from pg_tables where schemaname = 'todos'
	and tablename in ('tasks', 'comments', 'labels', 'task_labels', 'projects',
	'sections', 'webhooks')")" = 7 ] ||
	die "The todos schema in $new is missing or incomplete."
[ "$(ask "$new" "select count(*) from pg_namespace
	where nspname = 'factory'")" = 0 ] ||
	die "Database $new already has a schema named factory."

owner=$(ask postgres "select pg_get_userbyid(datdba) from pg_database
	where datname = '$new'")

copy | sql -d "$new" >/dev/null
echo 'factory board migrated'
