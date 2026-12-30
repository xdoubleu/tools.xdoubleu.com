-- name: ListSavedCommutes :many
SELECT
sc.id,
sc.user_id,
sc.label,
sc.origin_stop_id,
sc.destination_stop_id,
       sc.position,
sc.created_at,
sc.updated_at
FROM trains.saved_commutes AS sc
WHERE sc.user_id = $1
ORDER BY sc.position, sc.created_at;

-- name: InsertSavedCommute :one
INSERT INTO trains.saved_commutes
	(user_id, label, origin_stop_id, destination_stop_id, position)
VALUES ($1, $2, $3, $4, (
	SELECT COALESCE(MAX(position) + 1, 0)
	FROM trains.saved_commutes
WHERE user_id = $1
))
RETURNING id;

-- name: UpdateSavedCommute :execrows
UPDATE trains.saved_commutes
SET label = $3, position = $4, updated_at = NOW()
WHERE id = $1 AND user_id = $2;

-- name: DeleteSavedCommute :execrows
DELETE FROM trains.saved_commutes
WHERE id = $1 AND user_id = $2;

-- name: GetSavedCommute :one
SELECT
sc.id,
sc.user_id,
sc.label,
sc.origin_stop_id,
sc.destination_stop_id,
       sc.position,
sc.created_at,
sc.updated_at
FROM trains.saved_commutes AS sc
WHERE sc.id = $1 AND sc.user_id = $2;
