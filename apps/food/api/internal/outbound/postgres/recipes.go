package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"tools.xdoubleu.com/apps/food/api/internal/domain"
	"tools.xdoubleu.com/apps/food/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/apps/food/api/internal/services"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
	"tools.xdoubleu.com/common/api/kit/pagination"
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

	rows, err := sqlc.New(r.db).ListRecipes(ctx, sqlc.ListRecipesParams{
		People:   people,
		MealType: mealType,
		Effort:   effort,
		SqlLimit: int32(sqlLimit), //nolint:gosec // limit clamped by pagination
		Offset:   offset,
	})
	if err != nil {
		return nil, false, err
	}

	result := make([]domain.Recipe, 0, len(rows))
	for _, row := range rows {
		result = append(result, domain.Recipe{
			ID:           row.ID,
			UserID:       row.UserID,
			Name:         row.Name,
			BaseServings: int(row.BaseServings),
			IsDraft:      row.IsDraft,
			MealType:     row.MealType,
			Effort:       row.Effort,
			CreatedAt:    row.CreatedAt,
			UpdatedAt:    row.UpdatedAt,
			Instructions: "", BatchServings: nil, Ingredients: nil,
		})
	}

	page, hasMore := pagination.Split(result, safeLimit)
	return page, hasMore, nil
}

func (r *RecipesRepository) GetByID(
	ctx context.Context,
	id uuid.UUID,
) (*domain.Recipe, error) {
	row, err := sqlc.New(r.db).GetRecipeByID(ctx, id)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	recipe := domain.Recipe{
		ID:            row.ID,
		UserID:        row.UserID,
		Name:          row.Name,
		Instructions:  row.Instructions,
		BaseServings:  int(row.BaseServings),
		IsDraft:       row.IsDraft,
		MealType:      row.MealType,
		Effort:        row.Effort,
		CreatedAt:     row.CreatedAt,
		UpdatedAt:     row.UpdatedAt,
		BatchServings: nil, Ingredients: nil,
	}
	if row.BatchServings.Valid {
		batch := int(row.BatchServings.Int32)
		recipe.BatchServings = &batch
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
	var clientID *uuid.UUID
	if recipe.ID != uuid.Nil {
		id := recipe.ID
		clientID = &id
	}
	row, err := sqlc.New(r.db).CreateRecipe(ctx, sqlc.CreateRecipeParams{
		ID:            clientID,
		UserID:        recipe.UserID,
		Name:          recipe.Name,
		Instructions:  recipe.Instructions,
		BaseServings:  int32(recipe.BaseServings), //nolint:gosec // base servings are small
		BatchServings: pgInt4(recipe.BatchServings),
		IsDraft:       recipe.IsDraft,
		MealType:      recipe.MealType,
		Effort:        recipe.Effort,
	})
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	recipe.ID = row.ID
	recipe.CreatedAt = row.CreatedAt
	recipe.UpdatedAt = row.UpdatedAt
	return &recipe, nil
}

func (r *RecipesRepository) Update(
	ctx context.Context,
	recipe domain.Recipe,
) error {
	return sqlc.New(r.db).UpdateRecipe(ctx, sqlc.UpdateRecipeParams{
		ID:            recipe.ID,
		Name:          recipe.Name,
		Instructions:  recipe.Instructions,
		BaseServings:  int32(recipe.BaseServings), //nolint:gosec // base servings are small
		BatchServings: pgInt4(recipe.BatchServings),
		IsDraft:       recipe.IsDraft,
		MealType:      recipe.MealType,
		Effort:        recipe.Effort,
	})
}

// Delete refuses a recipe that is on a plan of people. A plan of someone who was in
// the family before keeps only its name.
func (r *RecipesRepository) Delete(
	ctx context.Context,
	id uuid.UUID,
	people []string,
) error {
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		if err := q.DetachRecipeFromOtherPlans(
			ctx, sqlc.DetachRecipeFromOtherPlansParams{
				ID: id, People: people,
			},
		); err != nil {
			return err
		}
		return q.DeleteRecipe(ctx, sqlc.DeleteRecipeParams{
			ID: id, People: people,
		})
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
	q := sqlc.New(r.db)
	if err := q.DeleteIngredients(ctx, recipeID); err != nil {
		return err
	}

	for i, ing := range ingredients {
		err := q.InsertIngredient(ctx, sqlc.InsertIngredientParams{
			RecipeID:         recipeID,
			Name:             ing.Name,
			Amount:           ing.Amount,
			Unit:             ing.Unit,
			SortOrder:        int32(i),
			GroupName:        ing.GroupName,
			AlternativeGroup: ing.AlternativeGroup,
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (r *RecipesRepository) GetIngredients(
	ctx context.Context,
	recipeID uuid.UUID,
) ([]domain.Ingredient, error) {
	rows, err := sqlc.New(r.db).GetIngredients(ctx, recipeID)
	if err != nil {
		return nil, err
	}
	result := make([]domain.Ingredient, 0, len(rows))
	for _, row := range rows {
		result = append(result, domain.Ingredient{
			ID:               row.ID,
			RecipeID:         row.RecipeID,
			Name:             row.Name,
			Amount:           row.Amount,
			Unit:             row.Unit,
			SortOrder:        int(row.SortOrder),
			GroupName:        row.GroupName,
			AlternativeGroup: row.AlternativeGroup,
		})
	}
	return result, nil
}
