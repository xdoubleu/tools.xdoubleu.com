package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/apps/food/api/internal/domain"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/kit/api/pagination"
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

	rows, err := r.db.Query(ctx, `
		SELECT p.id, p.owner_user_id, p.name,
		       p.ical_token, p.created_at, p.updated_at,
		       p.ical_hide_slots, p.ical_hide_past
		FROM mealplans.plans p
		WHERE p.owner_user_id = ANY($1)
		ORDER BY (
			SELECT max(m.meal_date) FROM mealplans.plan_meals m WHERE m.plan_id = p.id
		) DESC NULLS LAST, p.name, p.id
		LIMIT $2 OFFSET $3`,
		people, sqlLimit, offset,
	)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()

	var result []domain.Plan
	for rows.Next() {
		var plan domain.Plan
		if err = rows.Scan(
			&plan.ID, &plan.OwnerUserID, &plan.Name,
			&plan.ICalToken, &plan.CreatedAt, &plan.UpdatedAt,
			&plan.ICalHideSlots, &plan.ICalHidePast,
		); err != nil {
			return nil, false, err
		}
		plan.CanEdit = true
		result = append(result, plan)
	}
	if err = rows.Err(); err != nil {
		return nil, false, err
	}

	page, hasMore := pagination.Split(result, safeLimit)
	return page, hasMore, nil
}

func (r *PlansRepository) GetByID(
	ctx context.Context,
	id uuid.UUID,
	people []string,
) (*domain.Plan, error) {
	var plan domain.Plan
	err := r.db.QueryRow(ctx, `
		SELECT p.id, p.owner_user_id, p.name,
		       p.ical_token, p.created_at, p.updated_at,
		       p.ical_hide_slots, p.ical_hide_past
		FROM mealplans.plans p
		WHERE p.id = $1 AND p.owner_user_id = ANY($2)`,
		id, people,
	).Scan(
		&plan.ID, &plan.OwnerUserID, &plan.Name,
		&plan.ICalToken, &plan.CreatedAt, &plan.UpdatedAt,
		&plan.ICalHideSlots, &plan.ICalHidePast,
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	plan.CanEdit = true
	return &plan, nil
}

func (r *PlansRepository) GetByICalToken(
	ctx context.Context,
	token uuid.UUID,
) (*domain.Plan, error) {
	var plan domain.Plan
	err := r.db.QueryRow(ctx, `
		SELECT id, owner_user_id, name,
		       ical_token, created_at, updated_at,
		       ical_hide_slots, ical_hide_past
		FROM mealplans.plans
		WHERE ical_token = $1`,
		token,
	).Scan(
		&plan.ID, &plan.OwnerUserID, &plan.Name,
		&plan.ICalToken, &plan.CreatedAt, &plan.UpdatedAt,
		&plan.ICalHideSlots, &plan.ICalHidePast,
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return &plan, nil
}

func (r *PlansRepository) Create(
	ctx context.Context,
	plan domain.Plan,
) (*domain.Plan, error) {
	err := r.db.QueryRow(ctx, `
		INSERT INTO mealplans.plans (owner_user_id, name)
		VALUES ($1, $2)
		RETURNING id, ical_token, created_at, updated_at`,
		plan.OwnerUserID, plan.Name,
	).Scan(&plan.ID, &plan.ICalToken, &plan.CreatedAt, &plan.UpdatedAt)
	if err != nil {
		return nil, err
	}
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
	_, err := r.db.Exec(ctx, `
		UPDATE mealplans.plans
		SET name = $3, ical_hide_slots = $4, ical_hide_past = $5,
		    updated_at = now()
		WHERE id = $1 AND owner_user_id = ANY($2)`,
		plan.ID, people, plan.Name,
		plan.ICalHideSlots, plan.ICalHidePast,
	)
	return err
}

// RotateICalToken gives the plan a fresh iCal token and returns it.
func (r *PlansRepository) RotateICalToken(
	ctx context.Context,
	id uuid.UUID,
	people []string,
) (uuid.UUID, error) {
	var token uuid.UUID
	err := r.db.QueryRow(ctx, `
		UPDATE mealplans.plans
		SET ical_token = gen_random_uuid(), updated_at = now()
		WHERE id = $1 AND owner_user_id = ANY($2)
		RETURNING ical_token`,
		id, people,
	).Scan(&token)
	return token, postgres.PgxErrorToHTTPError(err)
}

func (r *PlansRepository) Delete(
	ctx context.Context,
	id uuid.UUID,
	people []string,
) error {
	_, err := r.db.Exec(ctx,
		`DELETE FROM mealplans.plans WHERE id = $1 AND owner_user_id = ANY($2)`,
		id, people,
	)
	return err
}

// CreateMeal inserts a meal. A non-nil meal.ID is used as the row ID and a
// repeat leaves the stored meal unchanged; an ID on another plan is
// ErrResourceNotFound.
func (r *PlansRepository) CreateMeal(
	ctx context.Context,
	meal domain.PlanMeal,
) (*domain.PlanMeal, error) {
	clientID := uuid.NullUUID{UUID: meal.ID, Valid: meal.ID != uuid.Nil}
	err := r.db.QueryRow(ctx, `
		INSERT INTO mealplans.plan_meals
		       (id, plan_id, meal_date, meal_slot, recipe_id, custom_name,
		        servings, exclude_from_shopping_list)
		VALUES (COALESCE($8::uuid, gen_random_uuid()), $1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (id) DO UPDATE SET id = EXCLUDED.id
			WHERE plan_meals.plan_id = EXCLUDED.plan_id
		RETURNING id`,
		meal.PlanID, meal.MealDate, meal.MealSlot,
		meal.RecipeID, meal.CustomName, meal.Servings,
		meal.ExcludeFromShoppingList, clientID,
	).Scan(&meal.ID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return &meal, nil
}

func (r *PlansRepository) DeleteMeal(
	ctx context.Context,
	mealID uuid.UUID,
	planID uuid.UUID,
) error {
	_, err := r.db.Exec(ctx,
		`DELETE FROM mealplans.plan_meals WHERE id = $1 AND plan_id = $2`,
		mealID, planID,
	)
	return err
}

// UpdateMeal replaces a meal's recipe/custom-name/servings/exclude fields;
// MoveMeal changes date and slot.
func (r *PlansRepository) UpdateMeal(
	ctx context.Context,
	meal domain.PlanMeal,
) error {
	_, err := r.db.Exec(ctx, `
		UPDATE mealplans.plan_meals
		SET recipe_id = $3, custom_name = $4, servings = $5,
		    exclude_from_shopping_list = $6
		WHERE id = $1 AND plan_id = $2`,
		meal.ID, meal.PlanID, meal.RecipeID, meal.CustomName,
		meal.Servings, meal.ExcludeFromShoppingList,
	)
	return postgres.PgxErrorToHTTPError(err)
}

// RecipeOf reports whether recipeID is of one of people.
func (r *PlansRepository) RecipeOf(
	ctx context.Context,
	recipeID uuid.UUID,
	people []string,
) (bool, error) {
	var ok bool
	err := r.db.QueryRow(ctx, `
		SELECT EXISTS (
		    SELECT 1 FROM recipes.recipes WHERE id = $1 AND user_id = ANY($2)
		)`, recipeID, people,
	).Scan(&ok)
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
	var rows pgx.Rows
	var err error

	const baseCols = `
		SELECT pm.id, pm.plan_id, pm.meal_date, pm.meal_slot,
		       r.id, COALESCE(gone.name, pm.custom_name), pm.servings,
		       pm.exclude_from_shopping_list OR gone.id IS NOT NULL,
		       r.name, pm.created_at
		FROM mealplans.plan_meals pm
		LEFT JOIN recipes.recipes r
		    ON r.id = pm.recipe_id AND r.user_id = ANY($2)
		LEFT JOIN recipes.recipes gone
		    ON gone.id = pm.recipe_id AND gone.user_id <> ALL($2)`

	if start.IsZero() {
		rows, err = r.db.Query(ctx,
			baseCols+`
			WHERE pm.plan_id = $1
			ORDER BY pm.meal_date, pm.meal_slot, pm.created_at, pm.id`,
			planID, people,
		)
	} else {
		rows, err = r.db.Query(ctx,
			baseCols+`
			WHERE pm.plan_id = $1
			  AND pm.meal_date BETWEEN $3 AND $4
			ORDER BY pm.meal_date, pm.meal_slot, pm.created_at, pm.id`,
			planID, people, start, end,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []domain.PlanMeal
	for rows.Next() {
		var meal domain.PlanMeal
		var recipeName *string
		if err = rows.Scan(
			&meal.ID,
			&meal.PlanID,
			&meal.MealDate,
			&meal.MealSlot,
			&meal.RecipeID,
			&meal.CustomName,
			&meal.Servings,
			&meal.ExcludeFromShoppingList,
			&recipeName,
			&meal.CreatedAt,
		); err != nil {
			return nil, err
		}
		if recipeName != nil {
			meal.RecipeName = *recipeName
		}
		result = append(result, meal)
	}
	return result, rows.Err()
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
	rows, err := r.db.Query(ctx, `
		SELECT recipe_id, mode() WITHIN GROUP (ORDER BY servings) AS servings
		FROM mealplans.plan_meals
		WHERE plan_id = $1
		  AND recipe_id IS NOT NULL
		  AND meal_slot = $2
		  AND EXTRACT(DOW FROM meal_date) = EXTRACT(DOW FROM $3::date)
		  AND recipe_id IN (
		      SELECT id FROM recipes.recipes
		      WHERE user_id = ANY($5) AND NOT is_draft
		  )
		GROUP BY recipe_id
		ORDER BY COUNT(*) DESC, MAX(meal_date) DESC
		LIMIT $4`,
		planID, slot, mealDate, limit, people,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []domain.RecipeSuggestion
	for rows.Next() {
		var s domain.RecipeSuggestion
		if err = rows.Scan(&s.RecipeID, &s.Servings); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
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
	rows, err := r.db.Query(ctx, `
		SELECT r.id, r.base_servings
		FROM mealplans.plans p
		JOIN recipes.recipes r ON r.user_id = ANY($6) AND NOT r.is_draft
		LEFT JOIN mealplans.plan_meals m
		  ON m.plan_id = p.id AND m.recipe_id = r.id
		WHERE p.id = $1
		  AND r.id <> ALL($3::uuid[])
		  AND NOT EXISTS (
		    SELECT 1 FROM mealplans.plan_meals w
		    WHERE w.plan_id = p.id AND w.recipe_id = r.id
		      AND date_trunc('week', w.meal_date) = date_trunc('week', $2::date)
		  )
		GROUP BY r.id, r.base_servings
		ORDER BY COUNT(m.id), MAX(m.meal_date) NULLS FIRST,
		         md5(r.id::text || $5::text), r.id
		LIMIT $4`,
		planID, mealDate, exclude, limit,
		planID.String()+mealDate.Format(time.DateOnly)+slot, people,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []domain.RecipeSuggestion
	for rows.Next() {
		var s domain.RecipeSuggestion
		if err = rows.Scan(&s.RecipeID, &s.Servings); err != nil {
			return nil, err
		}
		s.Fresh = true
		result = append(result, s)
	}
	return result, rows.Err()
}

func (r *PlansRepository) MoveMeal(
	ctx context.Context,
	mealID uuid.UUID,
	planID uuid.UUID,
	newDate time.Time,
	newSlot string,
) error {
	_, err := r.db.Exec(ctx, `
		UPDATE mealplans.plan_meals
		SET meal_date = $3, meal_slot = $4
		WHERE id = $1 AND plan_id = $2`,
		mealID, planID, newDate, newSlot,
	)
	return postgres.PgxErrorToHTTPError(err)
}
