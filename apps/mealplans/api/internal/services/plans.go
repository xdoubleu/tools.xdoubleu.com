package services

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/mealplans/api/internal/domain"
	"tools.xdoubleu.com/kit/api/database"
	"tools.xdoubleu.com/platform/api/app"
)

const (
	daysPerWeek = 7
	hoursPerDay = 24

	// DefaultPlanName names the plan List creates for a user with none.
	DefaultPlanName = "My Meal Plan"

	defaultServings = 2
)

// ErrMealContent and ErrMealSlot are the meal rules' bad-request errors.
var (
	ErrMealContent = app.NewBadRequestError("recipe ID or custom name is required")
	ErrMealSlot    = app.NewBadRequestError("invalid meal slot")
)

// WeekWindow returns the 7-day UTC window starting `offset` weeks from today.
func WeekWindow(offset int) (time.Time, time.Time) {
	today := time.Now().UTC().Truncate(hoursPerDay * time.Hour)
	start := today.AddDate(0, 0, daysPerWeek*offset)
	end := start.AddDate(0, 0, daysPerWeek-1)
	return start, end
}

// plansStore is the storage surface PlanService needs.
type plansStore interface {
	planStore
	mealStore
}

// planStore keeps meal plans.
type planStore interface {
	ListForFamily(
		ctx context.Context, familyID uuid.UUID, limit, offset int32,
	) ([]domain.Plan, bool, error)
	GetByID(ctx context.Context, id uuid.UUID, familyID uuid.UUID) (*domain.Plan, error)
	GetByICalToken(ctx context.Context, token uuid.UUID) (*domain.Plan, error)
	Create(ctx context.Context, plan domain.Plan) (*domain.Plan, error)
	Update(ctx context.Context, plan domain.Plan) error
	RotateICalToken(ctx context.Context, id, familyID uuid.UUID) (uuid.UUID, error)
	Delete(ctx context.Context, id uuid.UUID, familyID uuid.UUID) error
}

// mealStore keeps the meals on a plan.
type mealStore interface {
	GetMealsInWindow(
		ctx context.Context,
		planID uuid.UUID,
		start, end time.Time,
	) ([]domain.PlanMeal, error)
	SuggestRecipes(
		ctx context.Context,
		planID uuid.UUID,
		mealDate time.Time,
		slot string,
		limit int,
	) ([]domain.RecipeSuggestion, error)
	CreateMeal(ctx context.Context, meal domain.PlanMeal) (*domain.PlanMeal, error)
	UpdateMeal(ctx context.Context, meal domain.PlanMeal) error
	RecipeInFamily(ctx context.Context, recipeID, familyID uuid.UUID) (bool, error)
	DeleteMeal(ctx context.Context, mealID, planID uuid.UUID) error
	MoveMeal(
		ctx context.Context,
		mealID, planID uuid.UUID,
		newDate time.Time,
		newSlot string,
	) error
}

// familyStore resolves a user's family, creating a family-of-one on demand.
type familyStore interface {
	EnsureFamily(ctx context.Context, userID string) (uuid.UUID, error)
}

type PlanService struct {
	repo   plansStore
	family familyStore
}

func (s *PlanService) List(
	ctx context.Context,
	userID string,
	limit int32,
	offset int32,
) ([]domain.Plan, bool, error) {
	familyID, err := s.family.EnsureFamily(ctx, userID)
	if err != nil {
		return nil, false, err
	}
	list, hasMore, err := s.repo.ListForFamily(ctx, familyID, limit, offset)
	if err != nil {
		return nil, false, err
	}

	// Only an empty first page means no plans yet.
	if len(list) == 0 && offset == 0 {
		created, createErr := s.Create(
			ctx,
			userID,
			domain.Plan{ //nolint:exhaustruct // other fields optional
				Name: DefaultPlanName,
			},
		)
		if createErr != nil {
			return nil, false, createErr
		}
		list = []domain.Plan{*created}
	}
	return list, hasMore, nil
}

func (s *PlanService) Get(
	ctx context.Context,
	id uuid.UUID,
	userID string,
) (*domain.Plan, error) {
	familyID, err := s.family.EnsureFamily(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.repo.GetByID(ctx, id, familyID)
}

// GetWithWeek returns the plan, its meals for WeekWindow(offset), and the
// window bounds.
func (s *PlanService) GetWithWeek(
	ctx context.Context,
	id uuid.UUID,
	userID string,
	offset int,
) (*domain.Plan, time.Time, time.Time, error) {
	plan, err := s.Get(ctx, id, userID)
	if err != nil {
		return nil, time.Time{}, time.Time{}, err
	}

	windowStart, windowEnd := WeekWindow(offset)

	meals, err := s.GetMeals(ctx, id, userID, windowStart, windowEnd)
	if err != nil {
		return nil, time.Time{}, time.Time{}, err
	}
	plan.Meals = meals

	return plan, windowStart, windowEnd, nil
}

func (s *PlanService) GetMeals(
	ctx context.Context,
	planID uuid.UUID,
	userID string,
	start, end time.Time,
) ([]domain.PlanMeal, error) {
	if _, err := s.Get(ctx, planID, userID); err != nil {
		return nil, err
	}
	return s.repo.GetMealsInWindow(ctx, planID, start, end)
}

// suggestRecipesLimit caps how many suggestions are returned per cell.
const suggestRecipesLimit = 5

func (s *PlanService) SuggestRecipes(
	ctx context.Context,
	planID uuid.UUID,
	userID string,
	mealDate time.Time,
	slot string,
) ([]domain.RecipeSuggestion, error) {
	if _, err := s.Get(ctx, planID, userID); err != nil {
		return nil, err
	}
	return s.repo.SuggestRecipes(ctx, planID, mealDate, slot, suggestRecipesLimit)
}

func (s *PlanService) GetByICalToken(
	ctx context.Context,
	token uuid.UUID,
) (*domain.Plan, error) {
	plan, err := s.repo.GetByICalToken(ctx, token)
	if err != nil {
		return nil, err
	}

	meals, err := s.repo.GetMealsInWindow(ctx, plan.ID, time.Time{}, time.Time{})
	if err != nil {
		return nil, err
	}
	plan.Meals = meals
	return plan, nil
}

func (s *PlanService) Create(
	ctx context.Context,
	userID string,
	plan domain.Plan,
) (*domain.Plan, error) {
	familyID, err := s.family.EnsureFamily(ctx, userID)
	if err != nil {
		return nil, err
	}
	plan.OwnerUserID = userID
	plan.FamilyID = familyID
	return s.repo.Create(ctx, plan)
}

func (s *PlanService) Update(
	ctx context.Context,
	userID string,
	plan domain.Plan,
) error {
	existing, err := s.Get(ctx, plan.ID, userID)
	if err != nil {
		return err
	}
	plan.FamilyID = existing.FamilyID
	return s.repo.Update(ctx, plan)
}

// RotateICalToken replaces the plan's iCal token, revoking the old feed URL.
func (s *PlanService) RotateICalToken(
	ctx context.Context,
	id uuid.UUID,
	userID string,
) (uuid.UUID, error) {
	plan, err := s.Get(ctx, id, userID)
	if err != nil {
		return uuid.Nil, err
	}
	return s.repo.RotateICalToken(ctx, id, plan.FamilyID)
}

func (s *PlanService) Delete(
	ctx context.Context,
	id uuid.UUID,
	userID string,
) error {
	familyID, err := s.family.EnsureFamily(ctx, userID)
	if err != nil {
		return err
	}
	if _, err = s.repo.GetByID(ctx, id, familyID); err != nil {
		return err
	}
	return s.repo.Delete(ctx, id, familyID)
}

// normalizeMeal applies the rules shared by CreateMeal and UpdateMeal: a meal
// needs a recipe or a custom name, and defaults to two servings.
func normalizeMeal(meal domain.PlanMeal) (domain.PlanMeal, error) {
	if meal.RecipeID == nil && meal.CustomName == "" {
		return meal, ErrMealContent
	}
	if meal.Servings <= 0 {
		meal.Servings = defaultServings
	}
	return meal, nil
}

func (s *PlanService) CreateMeal(
	ctx context.Context,
	planID uuid.UUID,
	userID string,
	meal domain.PlanMeal,
) error {
	meal, err := normalizeMeal(meal)
	if err != nil {
		return err
	}
	plan, err := s.Get(ctx, planID, userID)
	if err != nil {
		return err
	}
	if err = s.requireFamilyRecipe(ctx, meal.RecipeID, plan.FamilyID); err != nil {
		return err
	}
	meal.PlanID = planID
	_, err = s.repo.CreateMeal(ctx, meal)
	return err
}

// requireFamilyRecipe refuses a recipe outside the plan's family, reporting
// it as not found so recipe IDs of other families stay unconfirmed.
func (s *PlanService) requireFamilyRecipe(
	ctx context.Context,
	recipeID *uuid.UUID,
	familyID uuid.UUID,
) error {
	if recipeID == nil {
		return nil
	}
	ok, err := s.repo.RecipeInFamily(ctx, *recipeID, familyID)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("recipe: %w", database.ErrResourceNotFound)
	}
	return nil
}

func (s *PlanService) UpdateMeal(
	ctx context.Context,
	planID uuid.UUID,
	userID string,
	meal domain.PlanMeal,
) error {
	meal, err := normalizeMeal(meal)
	if err != nil {
		return err
	}
	plan, err := s.Get(ctx, planID, userID)
	if err != nil {
		return err
	}
	if err = s.requireFamilyRecipe(ctx, meal.RecipeID, plan.FamilyID); err != nil {
		return err
	}
	meal.PlanID = planID
	return s.repo.UpdateMeal(ctx, meal)
}

func (s *PlanService) DeleteMeal(
	ctx context.Context,
	mealID uuid.UUID,
	planID uuid.UUID,
	userID string,
) error {
	if _, err := s.Get(ctx, planID, userID); err != nil {
		return err
	}
	return s.repo.DeleteMeal(ctx, mealID, planID)
}

func (s *PlanService) MoveMeal(
	ctx context.Context,
	mealID uuid.UUID,
	planID uuid.UUID,
	userID string,
	newDate time.Time,
	newSlot string,
) error {
	if !validSlot(newSlot) {
		return ErrMealSlot
	}
	if _, err := s.Get(ctx, planID, userID); err != nil {
		return err
	}
	return s.repo.MoveMeal(ctx, mealID, planID, newDate, newSlot)
}

func validSlot(slot string) bool {
	switch slot {
	case domain.SlotBreakfast, domain.SlotNoon, domain.SlotEvening:
		return true
	default:
		return false
	}
}
