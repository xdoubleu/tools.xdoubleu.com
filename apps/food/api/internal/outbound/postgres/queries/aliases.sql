-- name: ResolveAliasCanonical :one
WITH aliases AS (
    SELECT DISTINCT ON (alias)
alias,
canonical
    FROM shoppinglist.item_aliases
    WHERE owner_user_id = ANY(sqlc.arg('people')::text[])
    ORDER BY alias, ARRAY_POSITION(sqlc.arg('people')::text[], owner_user_id)
)

SELECT COALESCE(
    (SELECT canonical FROM aliases
WHERE alias = sqlc.arg('canonical')),
    sqlc.arg('canonical')
)::text;

-- name: UpdateAliasesCanonical :exec
UPDATE shoppinglist.item_aliases
SET canonical = sqlc.arg('canonical')
WHERE
    owner_user_id = ANY(sqlc.arg('people')::text[])
    AND canonical = sqlc.arg('alias');

-- name: DeleteAliases :exec
DELETE FROM shoppinglist.item_aliases
WHERE
    owner_user_id = ANY(sqlc.arg('people')::text[])
    AND alias = sqlc.arg('alias');

-- name: InsertAlias :exec
INSERT INTO shoppinglist.item_aliases (owner_user_id, alias, canonical)
VALUES (sqlc.arg('owner_user_id'), sqlc.arg('alias'), sqlc.arg('canonical'));

-- name: ListIngredientUnits :many
WITH aliases AS (
    SELECT DISTINCT ON (alias)
alias,
canonical
    FROM shoppinglist.item_aliases
    WHERE owner_user_id = ANY(sqlc.arg('people')::text[])
    ORDER BY alias, ARRAY_POSITION(sqlc.arg('people')::text[], owner_user_id)
)

SELECT
    COALESCE(a.canonical, LOWER(TRIM(i.name)))::text AS name,
    TRIM(i.unit)::text AS unit,
    ARRAY_AGG(DISTINCT r.id::text ORDER BY r.id::text)::text[] AS recipe_ids
FROM recipes.ingredients AS i
INNER JOIN recipes.recipes AS r ON i.recipe_id = r.id
LEFT JOIN aliases AS a ON a.alias = LOWER(TRIM(i.name))
WHERE r.user_id = ANY(sqlc.arg('people')::text[]) AND TRIM(i.name) != ''
GROUP BY COALESCE(a.canonical, LOWER(TRIM(i.name))), TRIM(i.unit)
ORDER BY COALESCE(a.canonical, LOWER(TRIM(i.name))), TRIM(i.unit);
