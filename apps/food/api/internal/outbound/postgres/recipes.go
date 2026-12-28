package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"tools.xdoubleu.com/apps/food/api/internal/domain"
	"tools.xdoubleu.com/apps/food/api/internal/services"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/kit/api/pagination"
)

// planMealsRecipeFK is the meal-plan foreign key to recipes. Matching its name
// keeps this app unaware of the mealplans schema that owns the table.
const planMealsRecipeFK = "plan_meals_recipe_id_fkey"

type RecipesRepository struct {
	db postgres.DB
}

// ListOf returns a page of the recipes of people without Instructions or
// Ingredients: a list query never selects a wide TEXT column,
// so GetByID is the only read for them.
func (r *RecipesRepository) ListOf(
	ctx context.Context,
	people []string,
	mealType string,
	effort string,
	limit int32,
	offset int32,
) ([]domain.Recipe, bool, error) {
	safeLimit, sqlLimit := pagination.Clamp(limit)

	rows, err := r.db.Query(ctx, `
		SELECT r.id, r.user_id, r.name,
		       r.base_servings, r.is_draft, r.meal_type, r.effort,
		       r.created_at, r.updated_at
		FROM recipes.recipes r
		WHERE r.user_id = ANY($1)
		  AND ($2 = '' OR r.meal_type = $2)
		  AND ($3 = '' OR r.effort = $3)
		ORDER BY r.name, r.id
		LIMIT $4 OFFSET $5`,
		people, mealType, effort, sqlLimit, offset,
	)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()

	var result []domain.Recipe
	for rows.Next() {
		var recipe domain.Recipe
		if err = rows.Scan(
			&recipe.ID, &recipe.UserID, &recipe.Name,
			&recipe.BaseServings, &recipe.IsDraft, &recipe.MealType, &recipe.Effort,
			&recipe.CreatedAt, &recipe.UpdatedAt,
		); err != nil {
			return nil, false, err
		}
		result = append(result, recipe)
	}
	if err = rows.Err(); err != nil {
		return nil, false, err
	}

	page, hasMore := pagination.Split(result, safeLimit)
	return page, hasMore, nil
}

func (r *RecipesRepository) GetByID(
	ctx context.Context,
	id uuid.UUID,
) (*domain.Recipe, error) {
	var recipe domain.Recipe
	err := r.db.QueryRow(ctx, `
		SELECT id, user_id, name,
		instructions, base_servings, batch_servings, is_draft, meal_type, effort,
		created_at, updated_at
		FROM recipes.recipes
		WHERE id = $1`,
		id,
	).Scan(
		&recipe.ID, &recipe.UserID, &recipe.Name,
		&recipe.Instructions, &recipe.BaseServings, &recipe.BatchServings,
		&recipe.IsDraft, &recipe.MealType, &recipe.Effort,
		&recipe.CreatedAt, &recipe.UpdatedAt,
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return &recipe, nil
}

// Create inserts a recipe. A non-nil recipe.ID is used as the row ID, and a
// repeat returns the existing row; an ID from someone else is
// ErrResourceNotFound.
func (r *RecipesRepository) Create(
	ctx context.Context,
	recipe domain.Recipe,
) (*domain.Recipe, error) {
	clientID := uuid.NullUUID{UUID: recipe.ID, Valid: recipe.ID != uuid.Nil}
	err := r.db.QueryRow(
		ctx,
		`INSERT INTO recipes.recipes
		(id, user_id, name, instructions, base_servings, batch_servings,
		is_draft, meal_type, effort)
		VALUES (COALESCE($7::uuid, gen_random_uuid()), $1, $2, $3, $4, $5, $6, $8, $9)
		ON CONFLICT (id) DO UPDATE SET id = EXCLUDED.id
			WHERE recipes.user_id = EXCLUDED.user_id
		RETURNING id, created_at, updated_at`,
		recipe.UserID,
		recipe.Name,
		recipe.Instructions,
		recipe.BaseServings,
		recipe.BatchServings,
		recipe.IsDraft,
		clientID,
		recipe.MealType,
		recipe.Effort,
	).Scan(&recipe.ID, &recipe.CreatedAt, &recipe.UpdatedAt)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return &recipe, nil
}

func (r *RecipesRepository) Update(
	ctx context.Context,
	recipe domain.Recipe,
) error {
	_, err := r.db.Exec(
		ctx,
		`UPDATE recipes.recipes
		SET name = $2, instructions = $3,
		base_servings = $4, batch_servings = $5, is_draft = $6,
		meal_type = $7, effort = $8, updated_at = now()
		WHERE id = $1`,
		recipe.ID,
		recipe.Name,
		recipe.Instructions,
		recipe.BaseServings,
		recipe.BatchServings,
		recipe.IsDraft,
		recipe.MealType,
		recipe.Effort,
	)
	return err
}

// Delete refuses a recipe that is on a plan of people. A plan of someone who was in
// the family before keeps only its name.
func (r *RecipesRepository) Delete(
	ctx context.Context,
	id uuid.UUID,
	people []string,
) error {
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			UPDATE mealplans.plan_meals pm
			SET recipe_id = NULL, custom_name = r.name,
			    exclude_from_shopping_list = TRUE
			FROM mealplans.plans p, recipes.recipes r
			WHERE p.id = pm.plan_id AND r.id = pm.recipe_id AND r.id = $1
			  AND r.user_id = ANY($2) AND p.owner_user_id <> ALL($2)`,
			id, people,
		); err != nil {
			return err
		}
		_, err := tx.Exec(ctx,
			`DELETE FROM recipes.recipes WHERE id = $1 AND user_id = ANY($2)`,
			id, people,
		)
		return err
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) &&
		pgErr.Code == pgerrcode.ForeignKeyViolation &&
		pgErr.ConstraintName == planMealsRecipeFK {
		return services.ErrRecipeOnMealPlan
	}
	return err
}

func (r *RecipesRepository) ReplaceIngredients(
	ctx context.Context,
	recipeID uuid.UUID,
	ingredients []domain.Ingredient,
) error {
	_, err := r.db.Exec(ctx,
		`DELETE FROM recipes.ingredients WHERE recipe_id = $1`,
		recipeID,
	)
	if err != nil {
		return err
	}

	if len(ingredients) == 0 {
		return nil
	}

	//nolint:exhaustruct //other fields optional
	batch := &pgx.Batch{}
	for i, ing := range ingredients {
		batch.Queue(`
			INSERT INTO recipes.ingredients
			(recipe_id, name, amount, unit, sort_order, group_name, alternative_group)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			recipeID, ing.Name, ing.Amount, ing.Unit, i, ing.GroupName,
			ing.AlternativeGroup,
		)
	}

	br := r.db.SendBatch(ctx, batch)
	for range ingredients {
		if _, err = br.Exec(); err != nil {
			_ = br.Close()
			return err
		}
	}
	return br.Close()
}

func (r *RecipesRepository) GetIngredients(
	ctx context.Context,
	recipeID uuid.UUID,
) ([]domain.Ingredient, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, recipe_id, name, amount, unit, sort_order, group_name,
		       alternative_group
		FROM recipes.ingredients
		WHERE recipe_id = $1
		ORDER BY sort_order`,
		recipeID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []domain.Ingredient
	for rows.Next() {
		var ing domain.Ingredient
		if err = rows.Scan(
			&ing.ID, &ing.RecipeID, &ing.Name, &ing.Amount,
			&ing.Unit, &ing.SortOrder, &ing.GroupName, &ing.AlternativeGroup,
		); err != nil {
			return nil, err
		}
		result = append(result, ing)
	}
	return result, rows.Err()
}
