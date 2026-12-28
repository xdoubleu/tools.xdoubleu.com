-- Copies everyone's tasks on tools.xdoubleu.com to Todos' own database, one time: a
-- second run sees the note it left and stops, so what was removed since then doesn't
-- come back. The old tables aren't touched. Remove this file and its deploy step
-- together with those tables. cmd/api/copy_apps_test.go tests it.
\set ON_ERROR_STOP on
\if :{?old}
\else
\set old postgres
\set new todos
\endif
\connect :new
select coalesce(obj_description('todos'::regnamespace) like 'copied%', false) as copied \gset
\if :copied
\echo Todos already has everyone's tasks
\quit
\endif

\connect :old
begin isolation level repeatable read read only;
-- Pocket ID knows people by another id than the old accounts do.
do $$
begin
	if exists (
		select owner_user_id from todos.tasks
		union select owner_user_id from todos.projects
		union select owner_user_id from todos.labels
		except select user_id::text from auth.pocket_id_links
	) then
		raise exception 'a task, project or label belongs to an account that isn''t linked to Pocket ID';
	end if;
end $$;
\copy (select p.id, l.subject, p.name, p.color, p.created_at from todos.projects p join auth.pocket_id_links l on l.user_id::text = p.owner_user_id) to '/tmp/copy_projects'
\copy (select b.id, l.subject, b.name, b.color, b.created_at from todos.labels b join auth.pocket_id_links l on l.user_id::text = b.owner_user_id) to '/tmp/copy_labels'
\copy (select t.id, l.subject, t.project_id, t.title, t.description, t.due_date, t.priority, t.completed_at, t.created_at, t.updated_at, t.deadline, t.recur_rule from todos.tasks t join auth.pocket_id_links l on l.user_id::text = t.owner_user_id) to '/tmp/copy_tasks'
\copy (select task_id, label_id from todos.task_labels) to '/tmp/copy_task_labels'
\copy (select id, task_id, title, done, created_at from todos.subtasks) to '/tmp/copy_subtasks'
commit;

\connect :new
begin;
create temp table old_labels (id uuid, owner_user_id text, name text, color text, created_at timestamptz) on commit drop;
create temp table old_task_labels (task_id uuid, label_id uuid) on commit drop;
\copy old_labels from '/tmp/copy_labels'
\copy old_task_labels from '/tmp/copy_task_labels'
\copy todos.projects (id, owner_user_id, name, color, created_at) from '/tmp/copy_projects'
\copy todos.tasks (id, owner_user_id, project_id, title, description, due_date, priority, completed_at, created_at, updated_at, deadline, recur_rule) from '/tmp/copy_tasks'
\copy todos.subtasks (id, task_id, title, done, created_at) from '/tmp/copy_subtasks'
-- A label that was already made on the new address, by the same name, is the same one.
insert into todos.labels (id, owner_user_id, name, color, created_at)
select id, owner_user_id, name, color, created_at from old_labels
on conflict do nothing;
insert into todos.task_labels (task_id, label_id)
select t.task_id, n.id
from old_task_labels t
join old_labels o on o.id = t.label_id
join todos.labels n on n.owner_user_id = o.owner_user_id and lower(n.name) = lower(o.name);
comment on schema todos is 'copied from tools.xdoubleu.com';
commit;
\! rm /tmp/copy_projects /tmp/copy_labels /tmp/copy_tasks /tmp/copy_task_labels /tmp/copy_subtasks
