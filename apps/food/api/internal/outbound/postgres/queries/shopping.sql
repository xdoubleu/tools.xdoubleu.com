-- name: CheckPlanAccess :one
SELECT EXISTS(
    SELECT 1 FROM mealplans.plans AS p
    WHERE
        p.id = sqlc.arg('plan_id')
        AND p.owner_user_id = ANY(sqlc.arg('people')::text[])
);

-- name: GetCustomItems :many
SELECT
ci.id::text,
ci.name,
ci.unit,
ci.amount::float8
FROM shoppinglist.custom_items AS ci
WHERE ci.owner_user_id = ANY(sqlc.arg('people')::text[])
ORDER BY ci.name;

-- name: AddCustomItem :one
INSERT INTO shoppinglist.custom_items (id, owner_user_id, name, amount, unit)
VALUES (COALESCE(sqlc.narg('id')::uuid, GEN_RANDOM_UUID()),
        sqlc.arg('owner_user_id')::text, sqlc.arg('name'),
        sqlc.arg('amount')::float8, sqlc.arg('unit'))
ON CONFLICT (id) DO UPDATE SET id = excluded.id
    WHERE custom_items.owner_user_id = ANY(sqlc.arg('people')::text[])
RETURNING id::text, name, unit, amount::float8;

-- name: UpdateCustomItem :one
UPDATE shoppinglist.custom_items
SET
    name = sqlc.arg('name'),
    amount = sqlc.arg('amount')::float8,
    unit = sqlc.arg('unit')
WHERE id = sqlc.arg('id') AND owner_user_id = ANY(sqlc.arg('people')::text[])
RETURNING id::text, name, unit, amount::float8;

-- name: DeleteCustomItem :execrows
DELETE FROM shoppinglist.custom_items
WHERE id = sqlc.arg('id') AND owner_user_id = ANY(sqlc.arg('people')::text[]);

-- name: GetMealPlanExportItems :many
WITH aliases AS (
    SELECT DISTINCT ON (alias)
alias,
canonical
    FROM shoppinglist.item_aliases
    WHERE owner_user_id = ANY(sqlc.arg('people')::text[])
    ORDER BY alias, ARRAY_POSITION(sqlc.arg('people')::text[], owner_user_id)
),

recipe_effective_servings AS (
    SELECT
        r.id AS recipe_id,
        r.name AS recipe_name,
        r.base_servings::numeric,
        COALESCE(r.batch_servings, SUM(pm.servings))::numeric
            AS effective_servings
    FROM mealplans.plan_meals AS pm
    INNER JOIN recipes.recipes AS r
        ON pm.recipe_id = r.id AND r.user_id = ANY(sqlc.arg('people')::text[])
    WHERE pm.plan_id = sqlc.arg('plan_id')
      AND pm.meal_date BETWEEN sqlc.arg('start')::date AND sqlc.arg('end')::date
      AND NOT (
          pm.meal_date = sqlc.arg('start')::date
          AND pm.meal_slot = ANY(sqlc.arg('past_slots')::text[])
      )
    GROUP BY r.id, r.name, r.batch_servings, r.base_servings
)

SELECT
    res.recipe_name::text AS recipe_name,
    COALESCE(i.group_name, '')::text AS group_name,
    COALESCE(a.canonical, LOWER(TRIM(i.name)))::text AS name,
    i.unit::text AS unit,
    SUM(i.amount * res.effective_servings / res.base_servings)::float8
        AS total_amount
FROM recipe_effective_servings AS res
INNER JOIN recipes.ingredients AS i ON res.recipe_id = i.recipe_id
LEFT JOIN aliases AS a ON a.alias = LOWER(TRIM(i.name))
WHERE
    (
        i.group_name IS NULL
        OR NOT (i.group_name = ANY(sqlc.arg('excluded_groups')::text[]))
    )
  AND (i.alternative_group IS NULL OR NOT EXISTS (
      SELECT 1 FROM recipes.ingredients AS p
      WHERE p.recipe_id = i.recipe_id
        AND p.alternative_group = i.alternative_group
        AND p.sort_order < i.sort_order))
GROUP BY
    res.recipe_name,
    i.group_name,
    COALESCE(a.canonical, LOWER(TRIM(i.name))),
    i.unit

UNION ALL

SELECT
    '' AS recipe_name,
    '' AS group_name,
    COALESCE(
        a.canonical, LOWER(TRIM(SPLIT_PART(item, E'\t', 1)))
    )::text AS name,
    '' AS unit,
    COALESCE(
        SUM(NULLIF(TRIM(SPLIT_PART(item, E'\t', 2)), '')::numeric),
        0
    )::float8 AS total_amount
FROM mealplans.plan_meals AS pm
CROSS JOIN LATERAL
    UNNEST(STRING_TO_ARRAY(pm.custom_name, E'\n')) AS item
LEFT JOIN aliases AS a
    ON a.alias = LOWER(TRIM(SPLIT_PART(item, E'\t', 1)))
WHERE pm.plan_id = sqlc.arg('plan_id')
  AND pm.recipe_id IS NULL
  AND pm.exclude_from_shopping_list = FALSE
  AND pm.meal_date BETWEEN sqlc.arg('start')::date AND sqlc.arg('end')::date
  AND NOT (
      pm.meal_date = sqlc.arg('start')::date
      AND pm.meal_slot = ANY(sqlc.arg('past_slots')::text[])
  )
  AND TRIM(SPLIT_PART(item, E'\t', 1)) <> ''
GROUP BY
    COALESCE(a.canonical, LOWER(TRIM(SPLIT_PART(item, E'\t', 1))))

ORDER BY recipe_name, group_name, name;

-- name: GetPlanIngredientGroups :many
SELECT DISTINCT
r.name AS recipe_name,
COALESCE(i.group_name, '') AS group_name
FROM mealplans.plan_meals AS pm
INNER JOIN recipes.recipes AS r
    ON pm.recipe_id = r.id AND r.user_id = ANY(sqlc.arg('people')::text[])
INNER JOIN recipes.ingredients AS i ON r.id = i.recipe_id
WHERE pm.plan_id = sqlc.arg('plan_id')
  AND pm.meal_date BETWEEN sqlc.arg('start')::date AND sqlc.arg('end')::date
  AND NOT (
      pm.meal_date = sqlc.arg('start')::date
      AND pm.meal_slot = ANY(sqlc.arg('past_slots')::text[])
  )
  AND i.group_name IS NOT NULL
ORDER BY r.name, COALESCE(i.group_name, '');
