-- name: ListStores :many
SELECT id::text, name
FROM shoppinglist.stores
WHERE user_id = $1
ORDER BY name;

-- name: CreateStore :one
INSERT INTO shoppinglist.stores (id, user_id, name)
VALUES (COALESCE(sqlc.narg('id')::uuid, gen_random_uuid()), sqlc.arg('user_id'), sqlc.arg('name'))
ON CONFLICT (id) DO UPDATE SET id = EXCLUDED.id
    WHERE stores.user_id = EXCLUDED.user_id
RETURNING id::text, name;

-- name: RenameStore :one
UPDATE shoppinglist.stores
SET name = sqlc.arg('name')
WHERE id = sqlc.arg('id') AND user_id = sqlc.arg('user_id')
RETURNING id::text, name;

-- name: DeleteStore :execrows
DELETE FROM shoppinglist.stores
WHERE id = $1 AND user_id = $2;

-- name: GetStoreCategories :many
SELECT c.id::text, c.name
FROM shoppinglist.store_categories sc
JOIN shoppinglist.categories c ON c.id = sc.category_id
WHERE sc.store_id = $1
ORDER BY sc.sort_order;

-- name: DeleteStoreCategories :exec
DELETE FROM shoppinglist.store_categories WHERE store_id = $1;

-- name: InsertStoreCategory :exec
INSERT INTO shoppinglist.store_categories (store_id, category_id, sort_order)
SELECT sqlc.arg('store_id'), c.id, sqlc.arg('sort_order')
FROM shoppinglist.categories c
WHERE c.id = sqlc.arg('category_id') AND c.family_id = sqlc.arg('family_id');

-- name: CheckStoreOwnership :one
SELECT EXISTS (
    SELECT 1 FROM shoppinglist.stores
    WHERE id = $1 AND user_id = $2
);
