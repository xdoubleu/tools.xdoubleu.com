-- name: ListItemNames :many
WITH aliases AS (
    SELECT DISTINCT ON (alias) alias, canonical
    FROM shoppinglist.item_aliases
    WHERE owner_user_id = ANY(sqlc.arg('people')::text[])
    ORDER BY alias, array_position(sqlc.arg('people')::text[], owner_user_id)
),
sources AS (
    SELECT DISTINCT LOWER(TRIM(name)) AS name
    FROM shoppinglist.custom_items
    WHERE owner_user_id = ANY(sqlc.arg('people')::text[]) AND TRIM(name) != ''
    UNION
    SELECT DISTINCT LOWER(TRIM(i.name)) AS name
    FROM recipes.ingredients i
    JOIN recipes.recipes r ON r.id = i.recipe_id
    WHERE r.user_id = ANY(sqlc.arg('people')::text[]) AND TRIM(i.name) != ''
    UNION
    SELECT DISTINCT LOWER(TRIM(split_part(item, E'\t', 1))) AS name
    FROM mealplans.plan_meals pm
    JOIN mealplans.plans p ON p.id = pm.plan_id
        AND p.owner_user_id = ANY(sqlc.arg('people')::text[]),
         unnest(string_to_array(pm.custom_name, E'\n')) AS item
    WHERE pm.recipe_id IS NULL
      AND pm.exclude_from_shopping_list = FALSE
      AND TRIM(split_part(item, E'\t', 1)) != ''
),
active AS (
    SELECT name FROM sources
    UNION
    SELECT a.canonical
    FROM aliases a
    JOIN sources s ON s.name = a.alias
),
excluded AS (
    SELECT DISTINCT LOWER(TRIM(split_part(item, E'\t', 1))) AS name
    FROM mealplans.plan_meals pm
    JOIN mealplans.plans p ON p.id = pm.plan_id
        AND p.owner_user_id = ANY(sqlc.arg('people')::text[]),
         unnest(string_to_array(pm.custom_name, E'\n')) AS item
    WHERE pm.recipe_id IS NULL
      AND pm.exclude_from_shopping_list = TRUE
      AND TRIM(split_part(item, E'\t', 1)) != ''
),
names AS (
    SELECT name, FALSE AS excluded FROM active
    UNION ALL
    SELECT name, TRUE AS excluded FROM excluded
    WHERE name NOT IN (SELECT name FROM active)
)
SELECT
    n.name::text AS name,
    n.excluded::boolean AS excluded,
    COALESCE(a.canonical, '')::text AS merged_into
FROM names n
LEFT JOIN aliases a ON a.alias = n.name
ORDER BY n.name;

-- name: ListItemCategories :many
SELECT name, category_id::text
FROM shoppinglist.item_categories
WHERE family_id = $1
ORDER BY name;

-- name: DeleteItemCategory :exec
DELETE FROM shoppinglist.item_categories
WHERE family_id = $1 AND name = LOWER(TRIM($2));

-- name: SetItemCategory :execrows
INSERT INTO shoppinglist.item_categories (family_id, name, category_id)
SELECT sqlc.arg('family_id'), LOWER(TRIM(sqlc.arg('name'))), c.id
FROM shoppinglist.categories c
WHERE c.id = sqlc.arg('category_id') AND c.family_id = sqlc.arg('family_id')
ON CONFLICT (family_id, name)
DO UPDATE SET category_id = excluded.category_id;

-- name: SetItemExcludedMeals :exec
WITH names AS (
    SELECT LOWER(TRIM(sqlc.arg('name'))) AS name
    UNION
    SELECT alias FROM shoppinglist.item_aliases
    WHERE owner_user_id = ANY(sqlc.arg('people')::text[]) AND canonical = LOWER(TRIM(sqlc.arg('name')))
)
UPDATE mealplans.plan_meals pm
SET exclude_from_shopping_list = sqlc.arg('excluded')
FROM mealplans.plans p
WHERE pm.plan_id = p.id
  AND pm.recipe_id IS NULL
  AND p.owner_user_id = ANY(sqlc.arg('people')::text[])
  AND EXISTS (
      SELECT 1
      FROM unnest(string_to_array(pm.custom_name, E'\n')) AS item
      WHERE LOWER(TRIM(split_part(item, E'\t', 1)))
          IN (SELECT name FROM names)
  );

-- name: DeleteCustomItemsWithAliases :exec
WITH names AS (
    SELECT LOWER(TRIM(sqlc.arg('name'))) AS name
    UNION
    SELECT alias FROM shoppinglist.item_aliases
    WHERE owner_user_id = ANY(sqlc.arg('people')::text[]) AND canonical = LOWER(TRIM(sqlc.arg('name')))
)
DELETE FROM shoppinglist.custom_items
WHERE owner_user_id = ANY(sqlc.arg('people')::text[])
  AND LOWER(TRIM(name)) IN (SELECT name FROM names);
