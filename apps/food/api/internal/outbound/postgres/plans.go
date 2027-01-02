package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"tools.xdoubleu.com/apps/food/api/internal/domain"
	"tools.xdoubleu.com/apps/food/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
	"tools.xdoubleu.com/common/api/kit/pagination"
)

type PlansRepository struct {
	db postgres.DB
}

// ListOf returns the plans of people, the one with the latest meal first: the pages
// open that one.
func (r *PlansRepository) ListOf(
	ctx context.Context,
	people []string,
	limit int32,
	offset int32,
) ([]domain.Plan, bool, error) {
	safeLimit, sqlLimit := pagination.Clamp(limit)

	rows, err := sqlc.New(r.db).ListPlans(ctx, sqlc.ListPlansParams{
		People:   people,
		SqlLimit: int32(sqlLimit), //nolint:gosec // limit clamped by pagination
		Offset:   offset,
	})
	if err != nil {
		return nil, false, err
	}

	result := make([]domain.Plan, 0, len(rows))
	for _, row := range rows {
		result = append(result, domain.Plan{
			ID:            row.ID,
			OwnerUserID:   row.OwnerUserID,
			Name:          row.Name,
			CreatedAt:     row.CreatedAt,
			UpdatedAt:     row.UpdatedAt,
			CanEdit:       true,
			ICalHideSlots: row.IcalHideSlots,
			ICalHidePast:  row.IcalHidePast,
			Meals:         nil,
		})
	}

	page, hasMore := pagination.Split(result, safeLimit)
	return page, hasMore, nil
}

func (r *PlansRepository) GetByID(
	ctx context.Context,
	id uuid.UUID,
	people []string,
) (*domain.Plan, error) {
	row, err := sqlc.New(r.db).GetPlanByID(ctx, sqlc.GetPlanByIDParams{
		ID: id, People: people,
	})
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return &domain.Plan{
		ID:            row.ID,
		OwnerUserID:   row.OwnerUserID,
		Name:          row.Name,
		CreatedAt:     row.CreatedAt,
		UpdatedAt:     row.UpdatedAt,
		CanEdit:       true,
		ICalHideSlots: row.IcalHideSlots,
		ICalHidePast:  row.IcalHidePast,
		Meals:         nil,
	}, nil
}

func (r *PlansRepository) Create(
	ctx context.Context,
	plan domain.Plan,
) (*domain.Plan, error) {
	row, err := sqlc.New(r.db).CreatePlan(ctx, sqlc.CreatePlanParams{
		OwnerUserID: plan.OwnerUserID, Name: plan.Name,
	})
	if err != nil {
		return nil, err
	}
	plan.ID = row.ID
	plan.CreatedAt = row.CreatedAt
	plan.UpdatedAt = row.UpdatedAt
	plan.CanEdit = true
	return &plan, nil
}

func (r *PlansRepository) Update(
	ctx context.Context,
	plan domain.Plan,
	people []string,
) error {
	// ical_hide_slots is NOT NULL; a nil slice would be sent as NULL.
	if plan.ICalHideSlots == nil {
		plan.ICalHideSlots = []string{}
	}
	return sqlc.New(r.db).UpdatePlan(ctx, sqlc.UpdatePlanParams{
		ID:            plan.ID,
		People:        people,
		Name:          plan.Name,
		IcalHideSlots: plan.ICalHideSlots,
		IcalHidePast:  plan.ICalHidePast,
	})
}

func (r *PlansRepository) Delete(
	ctx context.Context,
	id uuid.UUID,
	people []string,
) error {
	return sqlc.New(r.db).DeletePlan(ctx, sqlc.DeletePlanParams{
		ID: id, People: people,
	})
}

// CreateMeal inserts a meal. A non-nil meal.ID is used as the row ID and a
// repeat leaves the stored meal unchanged; an ID on another plan is
// ErrResourceNotFound.
func (r *PlansRepository) CreateMeal(
	ctx context.Context,
	meal domain.PlanMeal,
) (*domain.PlanMeal, error) {
	var clientID *uuid.UUID
	if meal.ID != uuid.Nil {
		id := meal.ID
		clientID = &id
	}
	id, err := sqlc.New(r.db).CreateMeal(ctx, sqlc.CreateMealParams{
		ID:                      clientID,
		PlanID:                  meal.PlanID,
		MealDate:                meal.MealDate,
		MealSlot:                meal.MealSlot,
		RecipeID:                meal.RecipeID,
		CustomName:              meal.CustomName,
		Servings:                int32(meal.Servings), //nolint:gosec // servings are small
		ExcludeFromShoppingList: meal.ExcludeFromShoppingList,
	})
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	meal.ID = id
	return &meal, nil
}

func (r *PlansRepository) DeleteMeal(
	ctx context.Context,
	mealID uuid.UUID,
	planID uuid.UUID,
) error {
	return sqlc.New(r.db).DeleteMeal(ctx, sqlc.DeleteMealParams{
		ID: mealID, PlanID: planID,
	})
}

// UpdateMeal replaces a meal's recipe/custom-name/servings/exclude fields;
// MoveMeal changes date and slot.
func (r *PlansRepository) UpdateMeal(
	ctx context.Context,
	meal domain.PlanMeal,
) error {
	err := sqlc.New(r.db).UpdateMeal(ctx, sqlc.UpdateMealParams{
		ID:                      meal.ID,
		PlanID:                  meal.PlanID,
		RecipeID:                meal.RecipeID,
		CustomName:              meal.CustomName,
		Servings:                int32(meal.Servings), //nolint:gosec // servings are small
		ExcludeFromShoppingList: meal.ExcludeFromShoppingList,
	})
	return postgres.PgxErrorToHTTPError(err)
}

// RecipeOf reports whether recipeID is of one of people.
func (r *PlansRepository) RecipeOf(
	ctx context.Context,
	recipeID uuid.UUID,
	people []string,
) (bool, error) {
	ok, err := sqlc.New(r.db).RecipeOf(ctx, sqlc.RecipeOfParams{
		RecipeID: recipeID, People: people,
	})
	return ok, postgres.PgxErrorToHTTPError(err)
}

// GetMealsInWindow returns a plan's meals in the date range; a zero start
// returns all meals. A recipe of nobody among people, such as someone who left the
// family, is only a name that stays off the shopping list.
func (r *PlansRepository) GetMealsInWindow(
	ctx context.Context,
	planID uuid.UUID,
	people []string,
	start, end time.Time,
) ([]domain.PlanMeal, error) {
	q := sqlc.New(r.db)
	var result []domain.PlanMeal

	if start.IsZero() {
		rows, err := q.GetMealsInWindowAll(ctx, sqlc.GetMealsInWindowAllParams{
			PlanID: planID, People: people,
		})
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			meal := domain.PlanMeal{
				ID:                      row.ID,
				PlanID:                  row.PlanID,
				MealDate:                row.MealDate,
				MealSlot:                row.MealSlot,
				RecipeID:                row.RecipeID,
				CustomName:              row.CustomName,
				Servings:                int(row.Servings),
				ExcludeFromShoppingList: row.ExcludeFromShoppingList.Bool,
				CreatedAt:               row.CreatedAt,
				RecipeName:              "",
			}
			if row.RecipeName != nil {
				meal.RecipeName = *row.RecipeName
			}
			result = append(result, meal)
		}
		return result, nil
	}

	rows, err := q.GetMealsInWindow(ctx, sqlc.GetMealsInWindowParams{
		PlanID: planID, People: people, Start: start, End: end,
	})
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		meal := domain.PlanMeal{
			ID:                      row.ID,
			PlanID:                  row.PlanID,
			MealDate:                row.MealDate,
			MealSlot:                row.MealSlot,
			RecipeID:                row.RecipeID,
			CustomName:              row.CustomName,
			Servings:                int(row.Servings),
			ExcludeFromShoppingList: row.ExcludeFromShoppingList.Bool,
			CreatedAt:               row.CreatedAt,
			RecipeName:              "",
		}
		if row.RecipeName != nil {
			meal.RecipeName = *row.RecipeName
		}
		result = append(result, meal)
	}
	return result, nil
}

// freshSuggestions is how many of a cell's suggestions are reserved for
// rarely used recipes; unused familiar slots go to them as well.
const freshSuggestions = 2

// SuggestRecipes returns recipes planned before on the same weekday and slot,
// ranked by frequency then recency, followed by the non-draft recipes of people
// this plan used least, which are marked Fresh.
func (r *PlansRepository) SuggestRecipes(
	ctx context.Context,
	planID uuid.UUID,
	people []string,
	mealDate time.Time,
	slot string,
	limit int,
) ([]domain.RecipeSuggestion, error) {
	familiar, err := r.familiarSuggestions(
		ctx, planID, people, mealDate, slot, max(limit-freshSuggestions, 0),
	)
	if err != nil {
		return nil, err
	}

	exclude := make([]uuid.UUID, len(familiar))
	for i, s := range familiar {
		exclude[i] = s.RecipeID
	}
	fresh, err := r.freshSuggestions(
		ctx, planID, people, mealDate, slot, exclude, limit-len(familiar),
	)
	if err != nil {
		return nil, err
	}
	return append(familiar, fresh...), nil
}

func (r *PlansRepository) familiarSuggestions(
	ctx context.Context,
	planID uuid.UUID,
	people []string,
	mealDate time.Time,
	slot string,
	limit int,
) ([]domain.RecipeSuggestion, error) {
	rows, err := sqlc.New(r.db).FamiliarSuggestions(ctx, sqlc.FamiliarSuggestionsParams{
		PlanID:   planID,
		People:   people,
		MealDate: mealDate,
		Slot:     slot,
		Limit:    int32(limit), //nolint:gosec // suggestion limit is small
	})
	if err != nil {
		return nil, err
	}
	result := make([]domain.RecipeSuggestion, 0, len(rows))
	for _, row := range rows {
		if row.RecipeID == nil {
			continue
		}
		result = append(result, domain.RecipeSuggestion{
			RecipeID: *row.RecipeID, Servings: int(row.Servings), Fresh: false,
		})
	}
	return result, nil
}

// freshSuggestions orders the recipes of people by how often this plan used
// them, then by how long ago, skipping the excluded ones and any already
// planned in mealDate's week. Ties break on a hash seeded by the cell, so
// cells differ from each other but a cell's result is stable across reloads.
func (r *PlansRepository) freshSuggestions(
	ctx context.Context,
	planID uuid.UUID,
	people []string,
	mealDate time.Time,
	slot string,
	exclude []uuid.UUID,
	limit int,
) ([]domain.RecipeSuggestion, error) {
	if limit <= 0 {
		return nil, nil
	}
	rows, err := sqlc.New(r.db).FreshSuggestions(ctx, sqlc.FreshSuggestionsParams{
		PlanID:   planID,
		People:   people,
		MealDate: mealDate,
		Exclude:  exclude,
		Limit:    int32(limit), //nolint:gosec // suggestion limit is small
		Seed:     planID.String() + mealDate.Format(time.DateOnly) + slot,
	})
	if err != nil {
		return nil, err
	}
	result := make([]domain.RecipeSuggestion, 0, len(rows))
	for _, row := range rows {
		result = append(result, domain.RecipeSuggestion{
			RecipeID: row.ID, Servings: int(row.BaseServings), Fresh: true,
		})
	}
	return result, nil
}

func (r *PlansRepository) MoveMeal(
	ctx context.Context,
	mealID uuid.UUID,
	planID uuid.UUID,
	newDate time.Time,
	newSlot string,
) error {
	err := sqlc.New(r.db).MoveMeal(ctx, sqlc.MoveMealParams{
		ID: mealID, PlanID: planID, MealDate: newDate, MealSlot: newSlot,
	})
	return postgres.PgxErrorToHTTPError(err)
}

// pgInt4 is the sqlc nullable int param for batch_servings.
func pgInt4(v *int) pgtype.Int4 {
	if v == nil {
		return pgtype.Int4{Int32: 0, Valid: false}
	}
	value := int32(*v) //nolint:gosec // batch servings are small
	return pgtype.Int4{Int32: value, Valid: true}
}
