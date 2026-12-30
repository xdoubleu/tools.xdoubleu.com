-- name: ListRecipes :many
SELECT
r.id,
r.user_id,
r.name,
       r.base_servings,
r.is_draft,
r.meal_type,
r.effort,
       r.created_at,
r.updated_at
FROM recipes.recipes AS r
WHERE r.user_id = ANY(sqlc.arg('people')::text[])
  AND (
      sqlc.arg('meal_type')::text = ''
      OR r.meal_type = sqlc.arg('meal_type')::text
  )
  AND (sqlc.arg('effort')::text = '' OR r.effort = sqlc.arg('effort')::text)
ORDER BY r.name, r.id
LIMIT sqlc.arg('sql_limit') OFFSET sqlc.arg('offset');

-- name: GetRecipeByID :one
SELECT
id,
user_id,
name,
       instructions,
base_servings,
batch_servings,
is_draft,
meal_type,
effort,
       created_at,
updated_at
FROM recipes.recipes
WHERE id = $1;

-- name: CreateRecipe :one
INSERT INTO recipes.recipes
    (id, user_id, name, instructions, base_servings, batch_servings,
     is_draft, meal_type, effort)
VALUES (COALESCE(sqlc.narg('id')::uuid, GEN_RANDOM_UUID()),
        sqlc.arg('user_id'), sqlc.arg('name'), sqlc.arg('instructions'),
        sqlc.arg('base_servings'), sqlc.narg('batch_servings'),
        sqlc.arg('is_draft'), sqlc.arg('meal_type'), sqlc.arg('effort'))
ON CONFLICT (id) DO UPDATE SET id = excluded.id
    WHERE recipes.user_id = excluded.user_id
RETURNING id, created_at, updated_at;

-- name: UpdateRecipe :exec
UPDATE recipes.recipes
SET name = sqlc.arg('name'), instructions = sqlc.arg('instructions'),
    base_servings = sqlc.arg('base_servings'),
    batch_servings = sqlc.narg('batch_servings'),
    is_draft = sqlc.arg('is_draft'),
    meal_type = sqlc.arg('meal_type'),
    effort = sqlc.arg('effort'),
    updated_at = NOW()
WHERE id = sqlc.arg('id');

-- name: DetachRecipeFromOtherPlans :exec
UPDATE mealplans.plan_meals pm
SET recipe_id = NULL, custom_name = r.name,
    exclude_from_shopping_list = TRUE
FROM mealplans.plans AS p, recipes.recipes AS r
WHERE p.id = pm.plan_id AND r.id = pm.recipe_id AND r.id = sqlc.arg('id')
  AND r.user_id = ANY(sqlc.arg('people')::text[])
  AND p.owner_user_id <> ALL(sqlc.arg('people')::text[]);

-- name: DeleteRecipe :exec
DELETE FROM recipes.recipes
WHERE id = sqlc.arg('id') AND user_id = ANY(sqlc.arg('people')::text[]);

-- name: DeleteIngredients :exec
DELETE FROM recipes.ingredients
WHERE recipe_id = $1;

-- name: InsertIngredient :exec
INSERT INTO recipes.ingredients
    (recipe_id, name, amount, unit, sort_order, group_name, alternative_group)
VALUES (sqlc.arg('recipe_id'), sqlc.arg('name'), sqlc.arg('amount')::float8,
        sqlc.arg('unit'), sqlc.arg('sort_order'), sqlc.narg('group_name'),
        sqlc.narg('alternative_group'));

-- name: GetIngredients :many
SELECT
id,
recipe_id,
name,
amount::float8,
unit,
sort_order,
group_name,
       alternative_group
FROM recipes.ingredients
WHERE recipe_id = $1
ORDER BY sort_order;
