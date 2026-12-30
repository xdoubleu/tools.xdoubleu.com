-- name: ListCategories :many
SELECT
id::text,
name
FROM shoppinglist.categories
WHERE family_id = $1
ORDER BY name;

-- name: CreateCategory :one
INSERT INTO shoppinglist.categories (id, family_id, name)
VALUES
    (
        COALESCE(sqlc.narg('id')::uuid, GEN_RANDOM_UUID()),
        sqlc.arg('family_id'),
        sqlc.arg('name')
    )
ON CONFLICT (id) DO UPDATE SET id = excluded.id
    WHERE categories.family_id = excluded.family_id
RETURNING id::text, name;

-- name: RenameCategory :one
UPDATE shoppinglist.categories
SET name = sqlc.arg('name')
WHERE id = sqlc.arg('id') AND family_id = sqlc.arg('family_id')
RETURNING id::text, name;

-- name: DeleteCategory :execrows
DELETE FROM shoppinglist.categories
WHERE id = $1 AND family_id = $2;
