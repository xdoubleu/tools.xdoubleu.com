-- Copies the trips people saved on tools.xdoubleu.com to Trains' own database, one
-- time: a second run sees the note it left and stops, so a trip removed since then
-- doesn't come back. The old table isn't touched. Remove this file and its deploy
-- step together with that table. cmd/api/copy_apps_test.go tests it.
\set ON_ERROR_STOP on
\if :{?old}
\else
\set old postgres
\set new trains
\endif
\connect :new
select coalesce(obj_description('trains'::regnamespace) like 'copied%', false) as copied \gset
\if :copied
\echo Trains already has what people saved
\quit
\endif

\connect :old
begin isolation level repeatable read read only;
-- Pocket ID knows people by another id than the old accounts do.
do $$
begin
	if exists (
		select from trains.saved_commutes c
		where not exists (select from auth.pocket_id_links l where l.user_id::text = c.user_id)
	) then
		raise exception 'a saved trip belongs to an account that isn''t linked to Pocket ID';
	end if;
end $$;
\copy (select c.id, l.subject, c.label, c.origin_stop_id, c.destination_stop_id, c.position, c.created_at, c.updated_at from trains.saved_commutes c join auth.pocket_id_links l on l.user_id::text = c.user_id) to '/tmp/copy_commutes'
commit;

\connect :new
begin;
create temp table old_commutes (
	id uuid, user_id text, label text, origin_stop_id text, destination_stop_id text,
	position int, created_at timestamptz, updated_at timestamptz
) on commit drop;
\copy old_commutes from '/tmp/copy_commutes'
-- Someone who already saved the same trip on the new address keeps that one.
insert into trains.saved_commutes
	(id, user_id, label, origin_stop_id, destination_stop_id, position, created_at, updated_at)
select id, user_id, label, origin_stop_id, destination_stop_id, position, created_at, updated_at
from old_commutes
on conflict do nothing;
comment on schema trains is 'copied from tools.xdoubleu.com';
select count(*) as copied from old_commutes;
commit;
\! rm /tmp/copy_commutes
