-- name: CreatePoll :one
INSERT INTO polls.polls (
	owner_user_id, title, share_token, hide_participants, closes_at
)
VALUES ($1, $2, $3, $4, $5)
RETURNING id::text, title, share_token, hide_participants, created_at,
	closes_at, closed_at;

-- name: CreateOption :one
INSERT INTO polls.options (poll_id, starts_at)
VALUES ($1, $2)
RETURNING id::text, starts_at;

-- name: SetDeadline :execrows
UPDATE polls.polls SET closes_at = $3
WHERE id = $1 AND owner_user_id = $2;

-- name: ClosePoll :execrows
UPDATE polls.polls SET closed_at = COALESCE(closed_at, NOW())
WHERE id = $1 AND owner_user_id = $2;

-- name: ListPolls :many
SELECT
p.id::text,
p.title,
p.share_token,
p.hide_participants,
p.created_at,
	p.closes_at,
p.closed_at,
	(SELECT COUNT(*) FROM polls.votes AS v
WHERE v.poll_id = p.id) AS vote_count
FROM polls.polls AS p
WHERE p.owner_user_id = $1
ORDER BY p.created_at DESC, p.id ASC;

-- name: GetPoll :one
SELECT
p.id::text,
p.title,
p.share_token,
p.hide_participants,
p.created_at,
	p.closes_at,
p.closed_at
FROM polls.polls AS p
WHERE p.id = $1 AND p.owner_user_id = $2;

-- name: GetPollByToken :one
SELECT
p.id::text,
p.title,
p.share_token,
p.hide_participants,
p.created_at,
	p.closes_at,
p.closed_at
FROM polls.polls AS p
WHERE p.share_token = $1;

-- name: ListOptions :many
SELECT
id::text,
starts_at
FROM polls.options
WHERE poll_id = $1
ORDER BY starts_at, id;

-- name: ListVotes :many
SELECT
v.id::text,
v.name,
a.option_id,
a.answer
FROM polls.votes AS v
LEFT JOIN polls.vote_answers AS a ON v.id = a.vote_id
LEFT JOIN polls.options AS o ON a.option_id = o.id
WHERE v.poll_id = $1
ORDER BY v.created_at, v.id, o.starts_at;

-- name: LockPollVoteCount :one
SELECT (SELECT COUNT(*) FROM polls.votes AS v
WHERE v.poll_id = p.id) AS vote_count
FROM polls.polls AS p
WHERE p.id = $1 FOR UPDATE;

-- name: CreateVote :one
INSERT INTO polls.votes (poll_id, name, secret_hash) VALUES ($1, $2, $3)
RETURNING id::text, name;

-- name: LockVote :one
SELECT secret_hash FROM polls.votes
WHERE id = $1 AND poll_id = $2 FOR UPDATE;

-- name: UpdateVoteName :exec
UPDATE polls.votes SET name = $2, updated_at = NOW()
WHERE id = $1;

-- name: DeleteVoteAnswers :exec
DELETE FROM polls.vote_answers
WHERE vote_id = $1;

-- name: InsertVoteAnswer :exec
INSERT INTO polls.vote_answers (vote_id, option_id, answer)
VALUES ($1, $2, $3);
