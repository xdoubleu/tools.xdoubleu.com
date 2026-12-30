-- name: FindFamily :one
SELECT
me.family_id,
	array_agg(member.user_id ORDER BY member.joined_at, member.user_id)::text[]
	    AS members
FROM family.members AS me
INNER JOIN family.members AS member ON me.family_id = member.family_id
WHERE me.user_id = $1
GROUP BY me.family_id;

-- name: LockMembers :exec
LOCK TABLE family.members IN SHARE ROW EXCLUSIVE MODE;

-- name: InsertFamily :one
INSERT INTO family.families DEFAULT VALUES RETURNING id;

-- name: GetMembership :one
SELECT
me.family_id,
me.alone_family_id,
NOT exists(
	SELECT 1 FROM family.members AS other
	WHERE other.family_id = me.family_id AND other.user_id <> me.user_id
)::boolean AS alone
FROM family.members AS me
WHERE me.user_id = $1;

-- name: InsertMember :exec
INSERT INTO family.members (user_id, family_id) VALUES ($1, $2);

-- name: DeleteInvitesFromUser :exec
DELETE FROM family.invites
WHERE from_user_id = $1;

-- name: MoveMember :exec
UPDATE family.members
SET family_id = $2, alone_family_id = $3, joined_at = now()
WHERE user_id = $1;

-- name: SentInvites :many
SELECT
i.id,
i.from_user_id,
i.email
FROM family.invites AS i
INNER JOIN family.members AS me ON i.family_id = me.family_id
WHERE me.user_id = $1
ORDER BY i.created_at, i.id;

-- name: ReceivedInvites :many
SELECT
id,
from_user_id,
email
FROM family.invites
WHERE email = $1
ORDER BY created_at, id;

-- name: CountOtherInvites :one
SELECT count(*) FROM family.invites
WHERE family_id = $1 AND email <> $2;

-- name: InsertInvite :exec
INSERT INTO family.invites (family_id, from_user_id, email)
VALUES ($1, $2, $3)
ON CONFLICT (family_id, email) DO NOTHING;

-- name: DeleteInviteForMember :execrows
DELETE FROM family.invites i USING family.members me
WHERE i.id = $1 AND me.user_id = $2 AND me.family_id = i.family_id;

-- name: DeleteInviteForEmail :execrows
DELETE FROM family.invites
WHERE id = $1 AND email = $2;

-- name: AcceptInvite :one
DELETE FROM family.invites
WHERE id = $1 AND email = $2
RETURNING family_id;
