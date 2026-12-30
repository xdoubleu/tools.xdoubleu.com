-- name: ListItemNames :many
WITH aliases AS (
    SELECT DISTINCT ON (alias)
alias,
canonical
    FROM shoppinglist.item_aliases
    WHERE owner_user_id = ANY(sqlc.arg('people')::text[])
    ORDER BY alias, ARRAY_POSITION(sqlc.arg('people')::text[], owner_user_id)
),

sources AS (
    SELECT DISTINCT LOWER(TRIM(name)) AS name
    FROM shoppinglist.custom_items
    WHERE owner_user_id = ANY(sqlc.arg('people')::text[]) AND TRIM(name) != ''
    UNION
    SELECT DISTINCT LOWER(TRIM(i.name)) AS name
    FROM recipes.ingredients AS i
    INNER JOIN recipes.recipes AS r ON i.recipe_id = r.id
    WHERE r.user_id = ANY(sqlc.arg('people')::text[]) AND TRIM(i.name) != ''
    UNION
    SELECT DISTINCT LOWER(TRIM(SPLIT_PART(item, E'\t', 1))) AS name
    FROM mealplans.plan_meals AS pm
    INNER JOIN mealplans.plans AS p ON pm.plan_id = p.id
        AND p.owner_user_id = ANY(sqlc.arg('people')::text[]),
         UNNEST(STRING_TO_ARRAY(pm.custom_name, E'\n')) AS item
    WHERE pm.recipe_id IS NULL
      AND pm.exclude_from_shopping_list = FALSE
      AND TRIM(SPLIT_PART(item, E'\t', 1)) != ''
),

active AS (
    SELECT name FROM sources
    UNION
    SELECT a.canonical
    FROM aliases AS a
    INNER JOIN sources AS s ON a.alias = s.name
),

excluded AS (
    SELECT DISTINCT LOWER(TRIM(SPLIT_PART(item, E'\t', 1))) AS name
    FROM mealplans.plan_meals AS pm
    INNER JOIN mealplans.plans AS p ON pm.plan_id = p.id
        AND p.owner_user_id = ANY(sqlc.arg('people')::text[]),
         UNNEST(STRING_TO_ARRAY(pm.custom_name, E'\n')) AS item
    WHERE pm.recipe_id IS NULL
      AND pm.exclude_from_shopping_list = TRUE
      AND TRIM(SPLIT_PART(item, E'\t', 1)) != ''
),

names AS (
    SELECT
name,
FALSE AS excluded
FROM active
    UNION ALL
    SELECT
name,
TRUE AS excluded
FROM excluded
    WHERE excluded.name NOT IN (SELECT active.name FROM active)
)

SELECT
    n.name::text AS name,
    n.excluded::boolean AS excluded,
    COALESCE(a.canonical, '')::text AS merged_into
FROM names AS n
LEFT JOIN aliases AS a ON n.name = a.alias
ORDER BY n.name;

-- name: ListItemCategories :many
SELECT
name,
category_id::text
FROM shoppinglist.item_categories
WHERE family_id = $1
ORDER BY name;

-- name: DeleteItemCategory :exec
DELETE FROM shoppinglist.item_categories
WHERE family_id = $1 AND name = LOWER(TRIM($2));

-- name: SetItemCategory :execrows
INSERT INTO shoppinglist.item_categories (family_id, name, category_id)
SELECT
    sqlc.arg('family_id') AS family_id,
    LOWER(TRIM(sqlc.arg('name'))) AS name,
    c.id AS category_id
FROM shoppinglist.categories AS c
WHERE c.id = sqlc.arg('category_id') AND c.family_id = sqlc.arg('family_id')
ON CONFLICT (family_id, name)
DO UPDATE SET category_id = excluded.category_id;

-- name: SetItemExcludedMeals :exec
WITH names AS (
    SELECT LOWER(TRIM(sqlc.arg('name'))) AS name
    UNION
    SELECT alias FROM shoppinglist.item_aliases
    WHERE
        owner_user_id = ANY(sqlc.arg('people')::text[])
        AND canonical = LOWER(TRIM(sqlc.arg('name')))
)

UPDATE mealplans.plan_meals pm
SET exclude_from_shopping_list = sqlc.arg('excluded')
FROM mealplans.plans AS p
WHERE pm.plan_id = p.id
  AND pm.recipe_id IS NULL
  AND p.owner_user_id = ANY(sqlc.arg('people')::text[])
  AND EXISTS (
      SELECT 1
      FROM UNNEST(STRING_TO_ARRAY(pm.custom_name, E'\n')) AS item
      WHERE LOWER(TRIM(SPLIT_PART(item, E'\t', 1)))
          IN (SELECT name FROM names)
  );

-- name: DeleteCustomItemsWithAliases :exec
WITH names AS (
    SELECT LOWER(TRIM(sqlc.arg('name'))) AS name
    UNION
    SELECT alias FROM shoppinglist.item_aliases
    WHERE
        owner_user_id = ANY(sqlc.arg('people')::text[])
        AND canonical = LOWER(TRIM(sqlc.arg('name')))
)

DELETE FROM shoppinglist.custom_items
WHERE owner_user_id = ANY(sqlc.arg('people')::text[])
  AND LOWER(TRIM(name)) IN (SELECT name FROM names);
