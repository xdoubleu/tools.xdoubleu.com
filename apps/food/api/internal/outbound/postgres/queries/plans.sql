-- name: ListPlans :many
SELECT
p.id,
p.owner_user_id,
p.name,
       p.created_at,
p.updated_at,
       p.ical_hide_slots,
p.ical_hide_past
FROM mealplans.plans AS p
WHERE p.owner_user_id = ANY(sqlc.arg('people')::text[])
ORDER BY (
    SELECT MAX(m.meal_date)
    FROM mealplans.plan_meals AS m
    WHERE m.plan_id = p.id
) DESC NULLS LAST, p.name, p.id ASC
LIMIT sqlc.arg('sql_limit') OFFSET sqlc.arg('offset');

-- name: GetPlanByID :one
SELECT
p.id,
p.owner_user_id,
p.name,
       p.created_at,
p.updated_at,
       p.ical_hide_slots,
p.ical_hide_past
FROM mealplans.plans AS p
WHERE
    p.id = sqlc.arg('id') AND p.owner_user_id = ANY(sqlc.arg('people')::text[]);

-- name: CreatePlan :one
INSERT INTO mealplans.plans (owner_user_id, name)
VALUES (sqlc.arg('owner_user_id'), sqlc.arg('name'))
RETURNING id, created_at, updated_at;

-- name: UpdatePlan :exec
UPDATE mealplans.plans
SET name = sqlc.arg('name'), ical_hide_slots = sqlc.arg('ical_hide_slots'),
    ical_hide_past = sqlc.arg('ical_hide_past'),
    updated_at = NOW()
WHERE id = sqlc.arg('id') AND owner_user_id = ANY(sqlc.arg('people')::text[]);

-- name: DeletePlan :exec
DELETE FROM mealplans.plans
WHERE id = sqlc.arg('id') AND owner_user_id = ANY(sqlc.arg('people')::text[]);

-- name: CreateMeal :one
INSERT INTO mealplans.plan_meals
       (id, plan_id, meal_date, meal_slot, recipe_id, custom_name,
        servings, exclude_from_shopping_list)
VALUES (COALESCE(sqlc.narg('id')::uuid, GEN_RANDOM_UUID()),
        sqlc.arg('plan_id'), sqlc.arg('meal_date'), sqlc.arg('meal_slot'),
        sqlc.narg('recipe_id'), sqlc.arg('custom_name'),
        sqlc.arg('servings'), sqlc.arg('exclude_from_shopping_list'))
ON CONFLICT (id) DO UPDATE SET id = excluded.id
    WHERE plan_meals.plan_id = excluded.plan_id
RETURNING id;

-- name: DeleteMeal :exec
DELETE FROM mealplans.plan_meals
WHERE id = sqlc.arg('id') AND plan_id = sqlc.arg('plan_id');

-- name: UpdateMeal :exec
UPDATE mealplans.plan_meals
SET recipe_id = sqlc.narg('recipe_id'), custom_name = sqlc.arg('custom_name'),
    servings = sqlc.arg('servings'),
    exclude_from_shopping_list = sqlc.arg('exclude_from_shopping_list')
WHERE id = sqlc.arg('id') AND plan_id = sqlc.arg('plan_id');

-- name: RecipeOf :one
SELECT EXISTS(
    SELECT 1 FROM recipes.recipes
    WHERE
        id = sqlc.arg('recipe_id') AND user_id = ANY(sqlc.arg('people')::text[])
);

-- name: GetMealsInWindowAll :many
SELECT
    pm.id,
    pm.plan_id,
    pm.meal_date,
    pm.meal_slot,
    r.id AS recipe_id,
    pm.servings,
    r.name AS recipe_name,
    pm.created_at,
    COALESCE(gone.name, pm.custom_name) AS custom_name,
    pm.exclude_from_shopping_list OR gone.id IS NOT NULL
        AS exclude_from_shopping_list
FROM mealplans.plan_meals AS pm
LEFT JOIN recipes.recipes AS r
    ON pm.recipe_id = r.id AND r.user_id = ANY(sqlc.arg('people')::text[])
LEFT JOIN recipes.recipes AS gone
    ON
        pm.recipe_id = gone.id
        AND gone.user_id <> ALL(sqlc.arg('people')::text[])
WHERE pm.plan_id = sqlc.arg('plan_id')
ORDER BY pm.meal_date, pm.meal_slot, pm.created_at, pm.id;

-- name: GetMealsInWindow :many
SELECT
    pm.id,
    pm.plan_id,
    pm.meal_date,
    pm.meal_slot,
    r.id AS recipe_id,
    pm.servings,
    r.name AS recipe_name,
    pm.created_at,
    COALESCE(gone.name, pm.custom_name) AS custom_name,
    pm.exclude_from_shopping_list OR gone.id IS NOT NULL
        AS exclude_from_shopping_list
FROM mealplans.plan_meals AS pm
LEFT JOIN recipes.recipes AS r
    ON pm.recipe_id = r.id AND r.user_id = ANY(sqlc.arg('people')::text[])
LEFT JOIN recipes.recipes AS gone
    ON
        pm.recipe_id = gone.id
        AND gone.user_id <> ALL(sqlc.arg('people')::text[])
WHERE pm.plan_id = sqlc.arg('plan_id')
  AND pm.meal_date BETWEEN sqlc.arg('start')::date AND sqlc.arg('end')::date
ORDER BY pm.meal_date, pm.meal_slot, pm.created_at, pm.id;

-- name: FamiliarSuggestions :many
SELECT
recipe_id,
MODE() WITHIN GROUP (ORDER BY servings)::int AS servings
FROM mealplans.plan_meals
WHERE plan_id = sqlc.arg('plan_id')
  AND recipe_id IS NOT NULL
  AND meal_slot = sqlc.arg('slot')
  AND EXTRACT(DOW FROM meal_date)
  = EXTRACT(DOW FROM sqlc.arg('meal_date')::date)
  AND recipe_id IN (
      SELECT rr.id FROM recipes.recipes AS rr
      WHERE
          rr.user_id = ANY(sqlc.arg('people')::text[]) AND NOT rr.is_draft
  )
GROUP BY recipe_id
ORDER BY COUNT(*) DESC, MAX(meal_date) DESC
LIMIT sqlc.arg('limit')::int;

-- name: FreshSuggestions :many
SELECT
r.id,
r.base_servings
FROM mealplans.plans AS p
INNER JOIN
    recipes.recipes AS r
ON r.user_id = ANY(sqlc.arg('people')::text[]) AND NOT r.is_draft
LEFT JOIN mealplans.plan_meals AS m
  ON p.id = m.plan_id AND r.id = m.recipe_id
WHERE p.id = sqlc.arg('plan_id')
  AND r.id <> ALL(sqlc.arg('exclude')::uuid[])
  AND NOT EXISTS (
    SELECT 1 FROM mealplans.plan_meals AS w
    WHERE w.plan_id = p.id AND w.recipe_id = r.id
      AND DATE_TRUNC('week', w.meal_date)
      = DATE_TRUNC('week', sqlc.arg('meal_date')::date)
  )
GROUP BY r.id, r.base_servings
ORDER BY COUNT(m.id), MAX(m.meal_date) NULLS FIRST,
         MD5(r.id::text || sqlc.arg('seed')::text), r.id
LIMIT sqlc.arg('limit')::int;

-- name: MoveMeal :exec
UPDATE mealplans.plan_meals
SET meal_date = sqlc.arg('meal_date'), meal_slot = sqlc.arg('meal_slot')
WHERE id = sqlc.arg('id') AND plan_id = sqlc.arg('plan_id');
