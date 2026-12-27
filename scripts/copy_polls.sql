-- Copies the polls people made on tools.xdoubleu.com to Polls' own database, once
-- per poll: one that is already there stays as it is, so running this again does no
-- harm. The old tables aren't touched. Remove this file and its deploy step once
-- every poll is over.
\set ON_ERROR_STOP on
begin isolation level repeatable read read only;
-- Pocket ID knows people by another id than the old accounts do.
do $$
begin
	if exists (
		select from polls.polls p
		where not exists (select from auth.pocket_id_links l where l.user_id::text = p.owner_user_id)
	) then
		raise exception 'a poll belongs to an account that isn''t linked to Pocket ID';
	end if;
end $$;
copy (
	select p.id, l.subject, p.title, p.share_token, p.created_at, p.hide_participants, p.closes_at, p.closed_at
	from polls.polls p join auth.pocket_id_links l on l.user_id::text = p.owner_user_id
) to '/tmp/copy_polls';
copy (select id, poll_id, starts_at from polls.options) to '/tmp/copy_options';
copy (select id, poll_id, name, secret_hash, created_at, updated_at from polls.votes) to '/tmp/copy_votes';
copy (select vote_id, option_id, answer from polls.vote_answers) to '/tmp/copy_answers';
commit;

\connect polls
begin;
create temp table old_polls (
	id uuid, owner_user_id text, title text, share_token text, created_at timestamptz,
	hide_participants boolean, closes_at timestamptz, closed_at timestamptz
) on commit drop;
create temp table old_options (id uuid, poll_id uuid, starts_at timestamptz) on commit drop;
create temp table old_votes (
	id uuid, poll_id uuid, name text, secret_hash text, created_at timestamptz, updated_at timestamptz
) on commit drop;
create temp table old_answers (vote_id uuid, option_id uuid, answer text) on commit drop;
copy old_polls from '/tmp/copy_polls';
copy old_options from '/tmp/copy_options';
copy old_votes from '/tmp/copy_votes';
copy old_answers from '/tmp/copy_answers';

delete from old_polls where id in (select id from polls.polls);
insert into polls.polls (id, owner_user_id, title, share_token, created_at, hide_participants, closes_at, closed_at)
select id, owner_user_id, title, share_token, created_at, hide_participants, closes_at, closed_at from old_polls;
insert into polls.options (id, poll_id, starts_at)
select id, poll_id, starts_at from old_options where poll_id in (select id from old_polls);
insert into polls.votes (id, poll_id, name, secret_hash, created_at, updated_at)
select id, poll_id, name, secret_hash, created_at, updated_at from old_votes
where poll_id in (select id from old_polls);
insert into polls.vote_answers (vote_id, option_id, answer)
select a.vote_id, a.option_id, a.answer from old_answers a join old_votes v on v.id = a.vote_id
where v.poll_id in (select id from old_polls);
select count(*) as copied from old_polls;
commit;
\! rm /tmp/copy_polls /tmp/copy_options /tmp/copy_votes /tmp/copy_answers
