package services

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/mealplans/internal/models"
	"tools.xdoubleu.com/internal/app"
	"tools.xdoubleu.com/internal/kit/database"
)

// fakePlansStore implements planStore and mealStore in memory for family-scoping tests.
type fakePlansStore struct {
	plan          *models.Plan
	getErr        error
	mealsInWindow []models.PlanMeal
	mealsErr      error
	listed        []models.Plan
	listedMore    bool
	created       []models.Plan
	lastMeal      models.PlanMeal
	// familyRecipes are the recipe IDs RecipeInFamily accepts.
	familyRecipes map[uuid.UUID]bool

	updated     bool
	deleted     bool
	mealCreated bool
	mealUpdated bool
	mealDeleted bool
	mealMoved   bool
}

func (f *fakePlansStore) ListForFamily(
	_ context.Context, _ uuid.UUID, _, _ int32,
) ([]models.Plan, bool, error) {
	return f.listed, f.listedMore, nil
}

func (f *fakePlansStore) GetByID(
	_ context.Context, _ uuid.UUID, familyID uuid.UUID,
) (*models.Plan, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	if f.plan.FamilyID != familyID {
		return nil, &app.HTTPError{
			Status:  http.StatusNotFound,
			Message: "plan not found",
		}
	}
	cp := *f.plan
	return &cp, nil
}

func (f *fakePlansStore) GetMealsInWindow(
	_ context.Context, _ uuid.UUID, _, _ time.Time,
) ([]models.PlanMeal, error) {
	if f.mealsErr != nil {
		return nil, f.mealsErr
	}
	return f.mealsInWindow, nil
}

func (f *fakePlansStore) SuggestRecipes(
	_ context.Context, _ uuid.UUID, _ time.Time, _ string, _ int,
) ([]models.RecipeSuggestion, error) {
	return nil, nil
}

func (f *fakePlansStore) GetByICalToken(
	_ context.Context, _ uuid.UUID,
) (*models.Plan, error) {
	cp := *f.plan
	return &cp, nil
}

func (f *fakePlansStore) Create(
	_ context.Context, plan models.Plan,
) (*models.Plan, error) {
	f.created = append(f.created, plan)
	return &plan, nil
}

func (f *fakePlansStore) Update(_ context.Context, _ models.Plan) error {
	f.updated = true
	return nil
}

func (f *fakePlansStore) RotateICalToken(
	_ context.Context,
	_ uuid.UUID,
	_ uuid.UUID,
) (uuid.UUID, error) {
	return uuid.New(), nil
}

func (f *fakePlansStore) Delete(_ context.Context, _ uuid.UUID, _ uuid.UUID) error {
	f.deleted = true
	return nil
}

func (f *fakePlansStore) CreateMeal(
	_ context.Context, meal models.PlanMeal,
) (*models.PlanMeal, error) {
	f.mealCreated = true
	f.lastMeal = meal
	return &meal, nil
}

func (f *fakePlansStore) UpdateMeal(_ context.Context, meal models.PlanMeal) error {
	f.mealUpdated = true
	f.lastMeal = meal
	return nil
}

func (f *fakePlansStore) RecipeInFamily(
	_ context.Context, recipeID, _ uuid.UUID,
) (bool, error) {
	return f.familyRecipes[recipeID], nil
}

func (f *fakePlansStore) DeleteMeal(_ context.Context, _, _ uuid.UUID) error {
	f.mealDeleted = true
	return nil
}

func (f *fakePlansStore) MoveMeal(
	_ context.Context, _, _ uuid.UUID, _ time.Time, _ string,
) error {
	f.mealMoved = true
	return nil
}

// fakeFamilyStore maps a user to a fixed family ID for tests.
type fakeFamilyStore struct {
	families map[string]uuid.UUID
	err      error
}

func (f *fakeFamilyStore) EnsureFamily(
	_ context.Context, userID string,
) (uuid.UUID, error) {
	if f.err != nil {
		return uuid.Nil, f.err
	}
	return f.families[userID], nil
}

//nolint:gochecknoglobals //shared fixtures for family-scoping tests
var (
	familyA = uuid.New()
	familyB = uuid.New()
)

func newFamilyStore() *fakeFamilyStore {
	//nolint:exhaustruct //err intentionally zero
	return &fakeFamilyStore{
		families: map[string]uuid.UUID{
			"owner":  familyA,
			"member": familyA,
			"editor": familyA,
			"other":  familyB,
		},
	}
}

func newPlanFixture() *models.Plan {
	//nolint:exhaustruct //only fields relevant to family scoping
	return &models.Plan{ID: uuid.New(), OwnerUserID: "owner", FamilyID: familyA}
}

func planHTTPStatus(t *testing.T, err error) int {
	t.Helper()
	var httpErr *app.HTTPError
	require.ErrorAs(t, err, &httpErr)
	return httpErr.Status
}

func TestPlanUpdate_FamilyMemberAllowed(t *testing.T) {
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakePlansStore{plan: newPlanFixture()}
	svc := &PlanService{plans: store, meals: store, family: newFamilyStore()}

	err := svc.Update(t.Context(), "editor", *store.plan)
	require.NoError(t, err)
	assert.True(t, store.updated)
}

func TestPlanUpdate_OtherFamilyForbidden(t *testing.T) {
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakePlansStore{plan: newPlanFixture()}
	svc := &PlanService{plans: store, meals: store, family: newFamilyStore()}

	err := svc.Update(t.Context(), "other", *store.plan)
	assert.Equal(t, http.StatusNotFound, planHTTPStatus(t, err))
	assert.False(t, store.updated)
}

func TestPlanDelete_OtherFamilyForbidden(t *testing.T) {
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakePlansStore{plan: newPlanFixture()}
	svc := &PlanService{plans: store, meals: store, family: newFamilyStore()}

	err := svc.Delete(t.Context(), uuid.New(), "other")
	assert.Equal(t, http.StatusNotFound, planHTTPStatus(t, err))
	assert.False(t, store.deleted)
}

func customMeal() models.PlanMeal {
	//nolint:exhaustruct //only the content matters
	return models.PlanMeal{CustomName: "pasta"}
}

func TestPlanMealMutations_OtherFamilyForbidden(t *testing.T) {
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakePlansStore{plan: newPlanFixture()}
	svc := &PlanService{plans: store, meals: store, family: newFamilyStore()}

	err := svc.CreateMeal(
		t.Context(), store.plan.ID, "other",
		customMeal(),
	)
	assert.Equal(t, http.StatusNotFound, planHTTPStatus(t, err))
	assert.False(t, store.mealCreated)

	err = svc.UpdateMeal(
		t.Context(), store.plan.ID, "other",
		customMeal(),
	)
	assert.Equal(t, http.StatusNotFound, planHTTPStatus(t, err))
	assert.False(t, store.mealUpdated)

	err = svc.DeleteMeal(t.Context(), uuid.New(), store.plan.ID, "other")
	assert.Equal(t, http.StatusNotFound, planHTTPStatus(t, err))
	assert.False(t, store.mealDeleted)

	err = svc.MoveMeal(
		t.Context(), uuid.New(), store.plan.ID, "other", time.Now(), models.SlotEvening,
	)
	assert.Equal(t, http.StatusNotFound, planHTTPStatus(t, err))
	assert.False(t, store.mealMoved)
}

func TestPlanMealMutations_AllowedForFamilyMember(t *testing.T) {
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakePlansStore{plan: newPlanFixture()}
	svc := &PlanService{plans: store, meals: store, family: newFamilyStore()}

	require.NoError(t, svc.CreateMeal(
		t.Context(), store.plan.ID, "editor",
		customMeal(),
	))
	require.NoError(t, svc.UpdateMeal(
		t.Context(), store.plan.ID, "editor",
		customMeal(),
	))
	require.NoError(t, svc.DeleteMeal(t.Context(), uuid.New(), store.plan.ID, "editor"))
	require.NoError(t, svc.MoveMeal(
		t.Context(), uuid.New(), store.plan.ID, "editor", time.Now(), models.SlotNoon,
	))
	assert.True(t, store.mealCreated)
	assert.True(t, store.mealUpdated)
	assert.True(t, store.mealDeleted)
	assert.True(t, store.mealMoved)
}

func TestWeekWindow_OffsetZeroIsCurrentWeek(t *testing.T) {
	start, end := WeekWindow(0)
	today := time.Now().UTC().Truncate(hoursPerDay * time.Hour)

	assert.Equal(t, today, start)
	assert.Equal(t, 6*24*time.Hour, end.Sub(start))
}

func TestWeekWindow_OffsetShiftsByWeeks(t *testing.T) {
	start1, _ := WeekWindow(1)
	start0, _ := WeekWindow(0)
	assert.Equal(t, 7*24*time.Hour, start1.Sub(start0))

	startNeg1, _ := WeekWindow(-1)
	assert.Equal(t, -7*24*time.Hour, startNeg1.Sub(start0))
}

func TestPlanGetWithWeek_ComputesWindowAndMeals(t *testing.T) {
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakePlansStore{plan: newPlanFixture()}
	svc := &PlanService{plans: store, meals: store, family: newFamilyStore()}

	plan, windowStart, windowEnd, err := svc.GetWithWeek(
		t.Context(), store.plan.ID, "owner", 2,
	)
	require.NoError(t, err)
	require.NotNil(t, plan)

	wantStart, wantEnd := WeekWindow(2)
	assert.Equal(t, wantStart, windowStart)
	assert.Equal(t, wantEnd, windowEnd)
}

func TestPlanGetWithWeek_PropagatesGetError(t *testing.T) {
	getErr := errors.New("db error")
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakePlansStore{plan: newPlanFixture(), getErr: getErr}
	svc := &PlanService{plans: store, meals: store, family: newFamilyStore()}

	_, _, _, err := svc.GetWithWeek(t.Context(), uuid.New(), "owner", 0)
	assert.ErrorIs(t, err, getErr)
}

func TestPlanGetWithWeek_PropagatesMealsError(t *testing.T) {
	mealsErr := errors.New("db error")
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakePlansStore{plan: newPlanFixture(), mealsErr: mealsErr}
	svc := &PlanService{plans: store, meals: store, family: newFamilyStore()}

	_, _, _, err := svc.GetWithWeek(t.Context(), store.plan.ID, "owner", 0)
	assert.ErrorIs(t, err, mealsErr)
}

func TestPlanCreate_ScopesToUsersFamily(t *testing.T) {
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakePlansStore{}
	svc := &PlanService{plans: store, meals: store, family: newFamilyStore()}

	//nolint:exhaustruct //other fields optional
	created, err := svc.Create(t.Context(), "member", models.Plan{Name: "Plan"})
	require.NoError(t, err)
	assert.Equal(t, "member", created.OwnerUserID)
	assert.Equal(t, familyA, created.FamilyID)
}

func TestPlanList_ScopesToUsersFamily(t *testing.T) {
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakePlansStore{}
	svc := &PlanService{plans: store, meals: store, family: newFamilyStore()}

	_, _, err := svc.List(t.Context(), "member", 10, 0)
	require.NoError(t, err)
}

// A family-resolution failure must propagate from every method.
func TestFamilyResolutionErrors_Propagate(t *testing.T) {
	familyErr := errors.New("family error")
	//nolint:exhaustruct //unset fields are the fixture defaults
	family := &fakeFamilyStore{err: familyErr}
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakePlansStore{plan: newPlanFixture()}
	svc := &PlanService{plans: store, meals: store, family: family}
	ctx := t.Context()

	_, _, err := svc.List(ctx, "member", 10, 0)
	assert.ErrorIs(t, err, familyErr)

	_, err = svc.Get(ctx, store.plan.ID, "member")
	assert.ErrorIs(t, err, familyErr)

	_, err = svc.GetMeals(ctx, store.plan.ID, "member", time.Now(), time.Now())
	assert.ErrorIs(t, err, familyErr)

	_, err = svc.SuggestRecipes(ctx, store.plan.ID, "member", time.Now(), "noon")
	assert.ErrorIs(t, err, familyErr)

	//nolint:exhaustruct //other fields optional
	_, err = svc.Create(ctx, "member", models.Plan{Name: "Plan"})
	assert.ErrorIs(t, err, familyErr)

	err = svc.Delete(ctx, store.plan.ID, "member")
	assert.ErrorIs(t, err, familyErr)
}

// A recipe ID from another family can't be attached to a plan.
func TestPlanMealMutations_ForeignRecipeNotFound(t *testing.T) {
	ownRecipe, foreignRecipe := uuid.New(), uuid.New()
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakePlansStore{
		plan:          newPlanFixture(),
		familyRecipes: map[uuid.UUID]bool{ownRecipe: true},
	}
	svc := &PlanService{plans: store, meals: store, family: newFamilyStore()}

	err := svc.CreateMeal(t.Context(), store.plan.ID, "editor",
		models.PlanMeal{RecipeID: &foreignRecipe}) //nolint:exhaustruct //recipe only
	require.ErrorIs(t, err, database.ErrResourceNotFound)
	assert.False(t, store.mealCreated)

	err = svc.UpdateMeal(t.Context(), store.plan.ID, "editor",
		models.PlanMeal{RecipeID: &foreignRecipe}) //nolint:exhaustruct //recipe only
	require.ErrorIs(t, err, database.ErrResourceNotFound)
	assert.False(t, store.mealUpdated)

	require.NoError(t, svc.CreateMeal(t.Context(), store.plan.ID, "editor",
		models.PlanMeal{RecipeID: &ownRecipe})) //nolint:exhaustruct //recipe only
	assert.True(t, store.mealCreated)
}

func TestPlanList_CreatesDefaultPlanWhenNone(t *testing.T) {
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakePlansStore{}
	svc := &PlanService{plans: store, meals: store, family: newFamilyStore()}

	list, _, err := svc.List(t.Context(), "member", 0, 0)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, DefaultPlanName, list[0].Name)
	assert.Equal(t, "member", list[0].OwnerUserID)
	assert.Equal(t, familyA, list[0].FamilyID)
	assert.Len(t, store.created, 1)
}

func TestPlanList_NoDefaultPlanOnLaterPageOrWhenPresent(t *testing.T) {
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakePlansStore{}
	svc := &PlanService{plans: store, meals: store, family: newFamilyStore()}

	list, _, err := svc.List(t.Context(), "member", 10, 10)
	require.NoError(t, err)
	assert.Empty(t, list)

	store.listed = []models.Plan{*newPlanFixture()}
	list, _, err = svc.List(t.Context(), "member", 0, 0)
	require.NoError(t, err)
	assert.Len(t, list, 1)
	assert.Empty(t, store.created)
}

func TestPlanMeal_RequiresRecipeOrName(t *testing.T) {
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakePlansStore{plan: newPlanFixture()}
	svc := &PlanService{plans: store, meals: store, family: newFamilyStore()}

	//nolint:exhaustruct //empty meal is the case
	empty := models.PlanMeal{}
	err := svc.CreateMeal(t.Context(), store.plan.ID, "editor", empty)
	require.ErrorIs(t, err, ErrMealContent)
	assert.Equal(t, http.StatusBadRequest, planHTTPStatus(t, err))
	assert.False(t, store.mealCreated)

	err = svc.UpdateMeal(t.Context(), store.plan.ID, "editor", empty)
	require.ErrorIs(t, err, ErrMealContent)
	assert.False(t, store.mealUpdated)
}

func TestPlanMeal_DefaultsServings(t *testing.T) {
	recipe := uuid.New()
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakePlansStore{
		plan:          newPlanFixture(),
		familyRecipes: map[uuid.UUID]bool{recipe: true},
	}
	svc := &PlanService{plans: store, meals: store, family: newFamilyStore()}

	//nolint:exhaustruct //only the recipe matters
	meal := models.PlanMeal{RecipeID: &recipe}
	require.NoError(t, svc.CreateMeal(t.Context(), store.plan.ID, "editor", meal))
	assert.Equal(t, 2, store.lastMeal.Servings)

	meal.Servings = 5
	require.NoError(t, svc.UpdateMeal(t.Context(), store.plan.ID, "editor", meal))
	assert.Equal(t, 5, store.lastMeal.Servings)
}

func TestPlanMoveMeal_RejectsInvalidSlot(t *testing.T) {
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakePlansStore{plan: newPlanFixture()}
	svc := &PlanService{plans: store, meals: store, family: newFamilyStore()}

	err := svc.MoveMeal(
		t.Context(), uuid.New(), store.plan.ID, "editor", time.Now(), "dinner",
	)
	require.ErrorIs(t, err, ErrMealSlot)
	assert.False(t, store.mealMoved)
}
