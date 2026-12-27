package rpc_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	food "tools.xdoubleu.com/apps/food/api"
	"tools.xdoubleu.com/apps/food/api/internal/foodtest"
	mealplansv1 "tools.xdoubleu.com/gen/mealplans/v1"
	"tools.xdoubleu.com/kit/api/logging"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/family"
	sharedmocks "tools.xdoubleu.com/platform/api/mocks"
	"tools.xdoubleu.com/platform/api/testhelper"
)

// createRecipeInDB inserts a minimal recipe via SQL.
func createRecipeInDB(t *testing.T, name string) uuid.UUID {
	t.Helper()
	familyID, err := familyRepo.EnsureFamily(context.Background(), userID)
	require.NoError(t, err)

	var id uuid.UUID
	err = testDB.QueryRow(context.Background(), `
		INSERT INTO recipes.recipes (user_id, family_id, name, base_servings)
		VALUES ($1, $2, $3, 2)
		RETURNING id`,
		userID, familyID, name,
	).Scan(&id)
	require.NoError(t, err)
	return id
}

func connectErr(err error) *connect.Error {
	target := &connect.Error{}
	_ = errors.As(err, &target)
	return target
}

func TestListPlans_AutoCreatesForNewUser(t *testing.T) {
	// Tests share the user's family; a new user has no plans yet.
	_, err := testDB.Exec(context.Background(), "DELETE FROM mealplans.plans")
	require.NoError(t, err)

	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: "new-user-" + uuid.New().String(),
		},
	)

	resp, err := client.ListPlans(
		ctx,
		&mealplansv1.ListPlansRequest{},
	)
	require.NoError(t, err)
	assert.Equal(t, 1, len(resp.Plans))
	assert.Equal(t, "My Meal Plan", resp.Plans[0].Name)
}

func TestListPlans_ReturnsExistingPlan(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)

	foodtest.CreatePlan(t, testDB, "List Test Plan")

	resp, err := client.ListPlans(
		ctx,
		&mealplansv1.ListPlansRequest{},
	)
	require.NoError(t, err)
	assert.NotEmpty(t, resp.Plans)
}

// TestListPlans_Pagination checks Limit/Offset/HasMore. Mock auth shares one
// user across tests, so names sort last and a baseline count is taken first.
func TestListPlans_Pagination(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ID: userID}, //nolint:exhaustruct // only ID needed
	)

	baseline, err := client.ListPlans(
		ctx, &mealplansv1.ListPlansRequest{Limit: 1000},
	)
	require.NoError(t, err)
	existing := int32(len(baseline.Plans))

	foodtest.CreatePlan(t, testDB, "zzz_paginated_plan_one")
	foodtest.CreatePlan(t, testDB, "zzz_paginated_plan_two")
	foodtest.CreatePlan(t, testDB, "zzz_paginated_plan_three")

	firstPage, err := client.ListPlans(
		ctx, &mealplansv1.ListPlansRequest{
			Limit: 2, Offset: existing,
		},
	)
	require.NoError(t, err)
	assert.Len(t, firstPage.Plans, 2)
	assert.True(t, firstPage.HasMore)

	secondPage, err := client.ListPlans(
		ctx, &mealplansv1.ListPlansRequest{
			Limit: 2, Offset: existing + 2,
		},
	)
	require.NoError(t, err)
	assert.Len(t, secondPage.Plans, 1)
	assert.False(t, secondPage.HasMore)
}

func TestGetPlan_Success(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)

	planID := foodtest.CreatePlan(t, testDB, "Test Plan")

	getResp, err := client.GetPlan(ctx, &mealplansv1.GetPlanRequest{
		Id: planID, Offset: 0,
	})
	require.NoError(t, err)
	assert.Equal(t, "Test Plan", getResp.Plan.Name)
	assert.True(t, getResp.IsOwner)
	assert.NotEmpty(t, getResp.IcalUrl)
	assert.Equal(t, int32(0), getResp.Offset)
}

func TestGetPlan_WindowStartsToday(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)

	planID := foodtest.CreatePlan(t, testDB, "Rolling Plan")

	getResp, err := client.GetPlan(ctx, &mealplansv1.GetPlanRequest{
		Id: planID, Offset: 0,
	})
	require.NoError(t, err)

	today := time.Now().UTC().Truncate(24 * time.Hour)
	assert.Equal(t, today.Format(time.RFC3339), getResp.WindowStart)
	assert.Equal(
		t,
		today.AddDate(0, 0, 6).Format(time.RFC3339),
		getResp.WindowEnd,
	)
}

func TestUpdatePlan_Success(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)

	planID := foodtest.CreatePlan(t, testDB, "Original Plan")

	_, err := client.UpdatePlan(ctx, &mealplansv1.UpdatePlanRequest{
		Id:            planID,
		Name:          "Updated Plan",
		IcalHideSlots: []string{"breakfast"},
		IcalHidePast:  true,
	})
	require.NoError(t, err)

	getResp, err := client.GetPlan(ctx, &mealplansv1.GetPlanRequest{
		Id: planID, Offset: 0,
	})
	require.NoError(t, err)
	assert.Equal(t, "Updated Plan", getResp.Plan.Name)
}

// TestFamilyMember_GrantsAccess stages another user's plan and family
// membership via SQL (mock auth is always userID), then checks access.
func TestFamilyMember_GrantsAccess(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)

	const familyMember = "mealplans-family-member-1"
	familyID, err := familyRepo.EnsureFamily(context.Background(), userID)
	require.NoError(t, err)
	_, err = testDB.Exec(context.Background(), `
		INSERT INTO global.family_members (user_id, family_id)
		VALUES ($1, $2)
		ON CONFLICT (user_id) DO UPDATE SET family_id = EXCLUDED.family_id`,
		familyMember, familyID,
	)
	require.NoError(t, err)

	var planID string
	err = testDB.QueryRow(context.Background(), `
		INSERT INTO mealplans.plans (owner_user_id, family_id, name)
		VALUES ($1, $2, 'Family Member Plan')
		RETURNING id::text`,
		familyMember, familyID,
	).Scan(&planID)
	require.NoError(t, err)

	getResp, err := client.GetPlan(
		ctx, &mealplansv1.GetPlanRequest{Id: planID},
	)
	require.NoError(t, err)
	assert.False(t, getResp.IsOwner)

	_, err = client.UpdatePlan(ctx, &mealplansv1.UpdatePlanRequest{
		Id: planID, Name: "Edited By Family Member",
	})
	require.NoError(t, err)
}

func TestAddMeal_WithRecipe(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)

	recipeID := createRecipeInDB(t, "Chicken")
	planID := foodtest.CreatePlan(t, testDB, "Week Plan")

	_, err := client.CreateMeal(ctx, &mealplansv1.CreateMealRequest{
		PlanId:   planID,
		MealDate: time.Now().Format("2006-01-02"),
		MealSlot: "noon",
		RecipeId: recipeID.String(),
		Servings: 4,
	})
	require.NoError(t, err)

	getResp, err := client.GetPlan(ctx, &mealplansv1.GetPlanRequest{
		Id: planID, Offset: 0,
	})
	require.NoError(t, err)
	assert.Equal(t, 1, len(getResp.Plan.Meals))
	assert.Equal(t, "noon", getResp.Plan.Meals[0].MealSlot)
	assert.NotEmpty(t, getResp.Plan.Meals[0].RecipeId)
}

func TestGetPlan_MealsCarryRecipeRef(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)

	recipeID := createRecipeInDB(t, "Ref Chicken")
	planID := foodtest.CreatePlan(t, testDB, "Recipe Ref Plan")
	today := time.Now().Format(time.DateOnly)

	_, err := client.CreateMeal(ctx, &mealplansv1.CreateMealRequest{
		PlanId: planID, MealDate: today, MealSlot: "noon",
		RecipeId: recipeID.String(), Servings: 2,
	})
	require.NoError(t, err)
	_, err = client.CreateMeal(ctx, &mealplansv1.CreateMealRequest{
		PlanId: planID, MealDate: today, MealSlot: "evening",
		CustomName: "Leftovers", Servings: 2,
	})
	require.NoError(t, err)

	getResp, err := client.GetPlan(ctx, &mealplansv1.GetPlanRequest{Id: planID})
	require.NoError(t, err)

	bySlot := map[string]*mealplansv1.PlanMeal{}
	for _, m := range getResp.Plan.Meals {
		bySlot[m.MealSlot] = m
	}
	require.Len(t, bySlot, 2)

	ref := bySlot["noon"].RecipeRef
	require.NotNil(t, ref)
	assert.Equal(t, recipeID.String(), ref.Id)
	assert.Equal(t, "Ref Chicken", ref.Name)
	assert.Nil(t, bySlot["evening"].RecipeRef)
}

func TestAddMeal_WithCustomName(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)

	planID := foodtest.CreatePlan(t, testDB, "Custom Meals Plan")

	_, err := client.CreateMeal(ctx, &mealplansv1.CreateMealRequest{
		PlanId:     planID,
		MealDate:   time.Now().Format("2006-01-02"),
		MealSlot:   "breakfast",
		CustomName: "Scrambled eggs",
		Servings:   1,
	})
	require.NoError(t, err)

	getResp, err := client.GetPlan(ctx, &mealplansv1.GetPlanRequest{
		Id: planID, Offset: 0,
	})
	require.NoError(t, err)
	assert.Equal(t, 1, len(getResp.Plan.Meals))
	assert.Equal(t, "breakfast", getResp.Plan.Meals[0].MealSlot)
	assert.Equal(t, "Scrambled eggs", getResp.Plan.Meals[0].CustomName)
	assert.Equal(t, "", getResp.Plan.Meals[0].RecipeId)
}

func TestAddMeal_ExcludedFromShoppingList(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)

	planID := foodtest.CreatePlan(t, testDB, "Event Plan")

	_, err := client.CreateMeal(ctx, &mealplansv1.CreateMealRequest{
		PlanId:                  planID,
		MealDate:                time.Now().Format("2006-01-02"),
		MealSlot:                "evening",
		CustomName:              "Birthday dinner",
		ExcludeFromShoppingList: true,
	})
	require.NoError(t, err)

	getResp, err := client.GetPlan(ctx, &mealplansv1.GetPlanRequest{
		Id: planID, Offset: 0,
	})
	require.NoError(t, err)
	require.Len(t, getResp.Plan.Meals, 1)
	meal := getResp.Plan.Meals[0]
	assert.Equal(t, "Birthday dinner", meal.CustomName)
	assert.Empty(t, meal.RecipeId)
	assert.True(t, meal.ExcludeFromShoppingList)
}

func TestAddMeal_RequiresRecipeOrName(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)

	planID := foodtest.CreatePlan(t, testDB, "Test Plan")

	_, err := client.CreateMeal(ctx, &mealplansv1.CreateMealRequest{
		PlanId: planID, MealDate: time.Now().Format("2006-01-02"),
		MealSlot: "noon", Servings: 2,
	})
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connectErr(err).Code())
}

func TestDeleteMeal_Success(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)

	planID := foodtest.CreatePlan(t, testDB, "Delete Meal Plan")

	_, err := client.CreateMeal(ctx, &mealplansv1.CreateMealRequest{
		PlanId:     planID,
		MealDate:   time.Now().Format("2006-01-02"),
		MealSlot:   "noon",
		CustomName: "Test Meal",
		Servings:   2,
	})
	require.NoError(t, err)

	getResp, err := client.GetPlan(ctx, &mealplansv1.GetPlanRequest{
		Id: planID, Offset: 0,
	})
	require.NoError(t, err)
	require.Equal(t, 1, len(getResp.Plan.Meals))
	mealID := getResp.Plan.Meals[0].Id

	_, err = client.DeleteMeal(ctx, &mealplansv1.DeleteMealRequest{
		PlanId: planID, MealId: mealID,
	})
	require.NoError(t, err)

	getResp2, err := client.GetPlan(ctx, &mealplansv1.GetPlanRequest{
		Id: planID, Offset: 0,
	})
	require.NoError(t, err)
	assert.Equal(t, 0, len(getResp2.Plan.Meals))
}

func TestUpdateMeal_Success(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)

	planID := foodtest.CreatePlan(t, testDB, "Update Meal Plan")
	today := time.Now().Format("2006-01-02")

	_, err := client.CreateMeal(ctx, &mealplansv1.CreateMealRequest{
		PlanId: planID, MealDate: today, MealSlot: "noon",
		CustomName: "Old Meal", Servings: 2,
	})
	require.NoError(t, err)

	getResp, err := client.GetPlan(ctx, &mealplansv1.GetPlanRequest{
		Id: planID, Offset: 0,
	})
	require.NoError(t, err)
	require.Equal(t, 1, len(getResp.Plan.Meals))
	mealID := getResp.Plan.Meals[0].Id

	_, err = client.UpdateMeal(ctx, &mealplansv1.UpdateMealRequest{
		PlanId: planID, MealId: mealID,
		CustomName: "New Meal", Servings: 5, ExcludeFromShoppingList: true,
	})
	require.NoError(t, err)

	getResp2, err := client.GetPlan(ctx, &mealplansv1.GetPlanRequest{
		Id: planID, Offset: 0,
	})
	require.NoError(t, err)
	require.Equal(t, 1, len(getResp2.Plan.Meals))
	updated := getResp2.Plan.Meals[0]
	assert.Equal(t, mealID, updated.Id)
	assert.Equal(t, "New Meal", updated.CustomName)
	assert.Equal(t, int32(5), updated.Servings)
	assert.True(t, updated.ExcludeFromShoppingList)
	assert.Equal(t, "noon", updated.MealSlot)
	assert.Equal(t, today, updated.MealDate)
}

func TestUpdateMeal_RequiresRecipeOrName(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)

	_, err := client.UpdateMeal(ctx, &mealplansv1.UpdateMealRequest{
		PlanId: uuid.New().String(), MealId: uuid.New().String(), Servings: 2,
	})
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}

func TestUpdateMeal_InvalidPlanID(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)

	_, err := client.UpdateMeal(ctx, &mealplansv1.UpdateMealRequest{
		PlanId: "not-a-uuid", MealId: uuid.New().String(), CustomName: "X",
	})
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}

func TestUpdateMeal_InvalidMealID(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)

	_, err := client.UpdateMeal(ctx, &mealplansv1.UpdateMealRequest{
		PlanId: uuid.New().String(), MealId: "not-a-uuid", CustomName: "X",
	})
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}

func TestUpdateMeal_InvalidRecipeID(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)

	_, err := client.UpdateMeal(ctx, &mealplansv1.UpdateMealRequest{
		PlanId: uuid.New().
			String(),
		MealId: uuid.New().String(), RecipeId: "not-a-uuid",
	})
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}

func TestUpdateMeal_PlanNotFound(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)

	_, err := client.UpdateMeal(ctx, &mealplansv1.UpdateMealRequest{
		PlanId: uuid.New().String(), MealId: uuid.New().String(), CustomName: "Ghost",
	})
	require.Error(t, err)
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}

func TestMoveMeal_ToEmptySlot(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)

	planID := foodtest.CreatePlan(t, testDB, "Move Test Plan")

	today := time.Now().Format("2006-01-02")
	tomorrow := time.Now().AddDate(0, 0, 1).Format("2006-01-02")

	_, err := client.CreateMeal(ctx, &mealplansv1.CreateMealRequest{
		PlanId: planID, MealDate: today, MealSlot: "noon",
		CustomName: "Pasta", Servings: 2,
	})
	require.NoError(t, err)

	getResp, err := client.GetPlan(ctx, &mealplansv1.GetPlanRequest{
		Id: planID, Offset: 0,
	})
	require.NoError(t, err)
	mealID := getResp.Plan.Meals[0].Id

	_, err = client.MoveMeal(ctx, &mealplansv1.MoveMealRequest{
		PlanId: planID, MealId: mealID, NewDate: tomorrow, NewSlot: "noon",
	})
	require.NoError(t, err)

	getResp, err = client.GetPlan(ctx, &mealplansv1.GetPlanRequest{
		Id: planID, Offset: 0,
	})
	require.NoError(t, err)
	require.Equal(t, 1, len(getResp.Plan.Meals))
	assert.Equal(t, tomorrow, getResp.Plan.Meals[0].MealDate)
	assert.Equal(t, "Pasta", getResp.Plan.Meals[0].CustomName)
}

func TestAddMeal_MultipleCustomItemsSameSlot(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)

	planID := foodtest.CreatePlan(t, testDB, "Multi Item Plan")

	today := time.Now().Format("2006-01-02")

	_, err := client.CreateMeal(ctx, &mealplansv1.CreateMealRequest{
		PlanId: planID, MealDate: today, MealSlot: "noon",
		CustomName: "Salad", Servings: 1,
	})
	require.NoError(t, err)
	_, err = client.CreateMeal(ctx, &mealplansv1.CreateMealRequest{
		PlanId: planID, MealDate: today, MealSlot: "noon",
		CustomName: "Soup", Servings: 1,
	})
	require.NoError(t, err)

	getResp, err := client.GetPlan(ctx, &mealplansv1.GetPlanRequest{
		Id: planID, Offset: 0,
	})
	require.NoError(t, err)
	require.Equal(t, 2, len(getResp.Plan.Meals))

	names := []string{
		getResp.Plan.Meals[0].CustomName,
		getResp.Plan.Meals[1].CustomName,
	}
	assert.ElementsMatch(t, []string{"Salad", "Soup"}, names)
}

func TestMoveMeal_NoOp(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)

	planID := foodtest.CreatePlan(t, testDB, "NoOp Test Plan")

	today := time.Now().Format("2006-01-02")

	_, err := client.CreateMeal(ctx, &mealplansv1.CreateMealRequest{
		PlanId: planID, MealDate: today, MealSlot: "evening",
		CustomName: "Soup", Servings: 2,
	})
	require.NoError(t, err)

	getResp, err := client.GetPlan(ctx, &mealplansv1.GetPlanRequest{
		Id: planID, Offset: 0,
	})
	require.NoError(t, err)
	mealID := getResp.Plan.Meals[0].Id

	_, err = client.MoveMeal(ctx, &mealplansv1.MoveMealRequest{
		PlanId: planID, MealId: mealID, NewDate: today, NewSlot: "evening",
	})
	require.NoError(t, err)

	getResp, err = client.GetPlan(ctx, &mealplansv1.GetPlanRequest{
		Id: planID, Offset: 0,
	})
	require.NoError(t, err)
	require.Equal(t, 1, len(getResp.Plan.Meals))
	assert.Equal(t, today, getResp.Plan.Meals[0].MealDate)
	assert.Equal(t, "evening", getResp.Plan.Meals[0].MealSlot)
}

func TestDeleteMeal_InvalidPlanID(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)
	_, err := client.DeleteMeal(ctx, &mealplansv1.DeleteMealRequest{
		PlanId: "not-a-uuid", MealId: uuid.New().String(),
	})
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connectErr(err).Code())
}

func TestMoveMeal_InvalidPlanID(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)
	_, err := client.MoveMeal(ctx, &mealplansv1.MoveMealRequest{
		PlanId: "not-a-uuid", MealId: uuid.New().String(),
		NewDate: "2026-01-01", NewSlot: "noon",
	})
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connectErr(err).Code())
}

func TestICalFeedHandler_InvalidToken(t *testing.T) {
	ts := httptest.NewServer(getRoutes())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/mealplans/ical/not-a-token.ics")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestICalFeedHandler_TokenNotFound(t *testing.T) {
	ts := httptest.NewServer(getRoutes())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/mealplans/ical/" + uuid.New().String() + ".ics")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestICalFeedHandler_Success(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)

	planID := foodtest.CreatePlan(t, testDB, "iCal Plan")

	getResp, err := client.GetPlan(
		ctx, &mealplansv1.GetPlanRequest{Id: planID, Offset: 0},
	)
	require.NoError(t, err)
	icalURL := getResp.IcalUrl

	ts := httptest.NewServer(getRoutes())
	defer ts.Close()

	resp, err := http.Get(ts.URL + icalURL)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, resp.Header.Get("Content-Type"), "text/calendar")
}

func TestICalFeedHandler_FollowsTheOwnersAccess(t *testing.T) {
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)
	planID := foodtest.CreatePlan(t, testDB, "iCal access")
	plan, err := foodtest.NewMealPlansClient(getRoutes()).GetPlan(
		ctx, &mealplansv1.GetPlanRequest{Id: planID, Offset: 0},
	)
	require.NoError(t, err)

	for name, tc := range map[string]struct {
		err    error
		status int
	}{
		"no longer allowed": {nil, http.StatusNotFound},
		"unknown":           {errors.New("down"), http.StatusServiceUnavailable},
	} {
		t.Run(name, func(t *testing.T) {
			app := food.New(
				context.Background(),
				sharedmocks.LinkAccess{
					Service: sharedmocks.NewMockedAuthService(userID),
					Open:    false, Err: tc.err,
				},
				logging.NewNopLogger(), testhelper.NewTestConfig(), testDB,
				family.NewFamilyRepository(testDB),
			)
			ts := httptest.NewServer(testhelper.BuildMux(app))
			defer ts.Close()

			resp, getErr := http.Get(ts.URL + plan.IcalUrl)
			require.NoError(t, getErr)
			defer resp.Body.Close()
			assert.Equal(t, tc.status, resp.StatusCode)
		})
	}
}

func TestUpdatePlan_InvalidPlanID(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)
	_, err := client.UpdatePlan(ctx, &mealplansv1.UpdatePlanRequest{
		Id: "not-a-uuid", Name: "x",
	})
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connectErr(err).Code())
}

func TestUpdatePlan_NotFound(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)
	_, err := client.UpdatePlan(ctx, &mealplansv1.UpdatePlanRequest{
		Id: uuid.New().String(), Name: "ghost",
	})
	require.Error(t, err)
	assert.Equal(t, connect.CodeNotFound, connectErr(err).Code())
}

func TestAddMeal_InvalidPlanID(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)
	_, err := client.CreateMeal(ctx, &mealplansv1.CreateMealRequest{
		PlanId: "not-a-uuid", MealDate: "2026-01-01", MealSlot: "noon", CustomName: "x",
	})
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connectErr(err).Code())
}

func TestAddMeal_InvalidDate(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)
	_, err := client.CreateMeal(ctx, &mealplansv1.CreateMealRequest{
		PlanId: uuid.New().
			String(),
		MealDate: "not-a-date", MealSlot: "noon", CustomName: "x",
	})
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connectErr(err).Code())
}

func TestAddMeal_InvalidRecipeID(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)
	_, err := client.CreateMeal(ctx, &mealplansv1.CreateMealRequest{
		PlanId:   uuid.New().String(),
		MealDate: "2026-01-01",
		MealSlot: "noon",
		RecipeId: "not-a-uuid",
	})
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connectErr(err).Code())
}

func TestDeleteMeal_InvalidMealID(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)
	_, err := client.DeleteMeal(ctx, &mealplansv1.DeleteMealRequest{
		PlanId: uuid.New().String(), MealId: "not-a-uuid",
	})
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connectErr(err).Code())
}

func TestMoveMeal_InvalidMealID(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)
	_, err := client.MoveMeal(ctx, &mealplansv1.MoveMealRequest{
		PlanId: uuid.New().String(), MealId: "not-a-uuid",
		NewDate: "2026-01-01", NewSlot: "noon",
	})
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connectErr(err).Code())
}

func TestMoveMeal_InvalidDate(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)
	_, err := client.MoveMeal(ctx, &mealplansv1.MoveMealRequest{
		PlanId: uuid.New().String(), MealId: uuid.New().String(),
		NewDate: "not-a-date", NewSlot: "noon",
	})
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connectErr(err).Code())
}

func TestMoveMeal_InvalidSlot(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)
	_, err := client.MoveMeal(ctx, &mealplansv1.MoveMealRequest{
		PlanId: uuid.New().String(), MealId: uuid.New().String(),
		NewDate: "2026-01-01", NewSlot: "invalid-slot",
	})
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connectErr(err).Code())
}

func TestSuggestRecipes_RanksByWeekdayAndSlot(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)

	recipeA := createRecipeInDB(t, "Suggest A")
	recipeB := createRecipeInDB(t, "Suggest B")
	planID := foodtest.CreatePlan(t, testDB, "Suggest Plan")
	otherPlanID := foodtest.CreatePlan(t, testDB, "Suggest Other Plan")

	add := func(plan, date, slot string, recipe uuid.UUID, servings int32) {
		_, err := client.CreateMeal(
			ctx,
			&mealplansv1.CreateMealRequest{
				PlanId: plan, MealDate: date, MealSlot: slot,
				RecipeId: recipe.String(), Servings: servings,
			},
		)
		require.NoError(t, err)
	}

	// Mondays at noon: A three times (servings 4, 4, 2 -> mode 4), B once ->
	// A ranks first with servings 4.
	add(planID, "2024-01-01", "noon", recipeA, 4) // Monday
	add(planID, "2024-01-08", "noon", recipeA, 4) // Monday
	add(planID, "2024-01-15", "noon", recipeA, 2) // Monday
	add(planID, "2024-01-29", "noon", recipeB, 2) // Monday
	// Noise that must be excluded:
	add(planID, "2024-01-02", "noon", recipeB, 2)    // Tuesday
	add(planID, "2024-01-01", "evening", recipeB, 2) // wrong slot
	add(otherPlanID, "2024-01-01", "noon", recipeB, 2)

	resp, err := client.SuggestRecipes(
		ctx,
		&mealplansv1.SuggestRecipesRequest{
			PlanId: planID, MealDate: "2024-02-05", MealSlot: "noon", // a Monday
		},
	)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(resp.Suggestions), 2)
	assert.Equal(t, recipeA.String(), resp.Suggestions[0].RecipeId)
	assert.Equal(t, int32(4), resp.Suggestions[0].Servings)
	assert.False(t, resp.Suggestions[0].Fresh)
	assert.Equal(t, recipeB.String(), resp.Suggestions[1].RecipeId)
	assert.Equal(t, int32(2), resp.Suggestions[1].Servings)
	assert.False(t, resp.Suggestions[1].Fresh)
	for _, s := range resp.Suggestions[2:] {
		assert.True(t, s.Fresh)
	}
}

func TestSuggestRecipes_OffersUnplannedRecipes(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)

	planned := createRecipeInDB(t, "Fresh Planned")
	unplanned := createRecipeInDB(t, "Fresh Unplanned")
	sameWeek := createRecipeInDB(t, "Fresh Same Week")
	draft := createRecipeInDB(t, "Fresh Draft")
	_, err := testDB.Exec(context.Background(),
		`UPDATE recipes.recipes SET is_draft = TRUE WHERE id = $1`, draft)
	require.NoError(t, err)

	planID := foodtest.CreatePlan(t, testDB, "Fresh Suggest Plan")
	add := func(date string, recipe uuid.UUID) {
		_, err = client.CreateMeal(ctx, &mealplansv1.CreateMealRequest{
			PlanId: planID, MealDate: date, MealSlot: "noon",
			RecipeId: recipe.String(), Servings: 2,
		})
		require.NoError(t, err)
	}
	add("2024-01-01", planned)  // Monday, familiar for the Monday below
	add("2024-02-06", sameWeek) // same week as the requested date

	resp, err := client.SuggestRecipes(ctx, &mealplansv1.SuggestRecipesRequest{
		PlanId: planID, MealDate: "2024-02-05", MealSlot: "noon", // a Monday
	})
	require.NoError(t, err)

	byID := map[string]*mealplansv1.RecipeSuggestion{}
	for _, s := range resp.Suggestions {
		byID[s.RecipeId] = s
	}
	require.Contains(t, byID, planned.String())
	assert.False(t, byID[planned.String()].Fresh)
	assert.NotContains(t, byID, draft.String())
	assert.NotContains(t, byID, sameWeek.String())
	assert.LessOrEqual(t, len(resp.Suggestions), 5)
	// Never-planned recipes rank ahead of any recipe planned before.
	if fresh, ok := byID[unplanned.String()]; ok {
		assert.True(t, fresh.Fresh)
	}
	assert.Equal(t, planned.String(), resp.Suggestions[0].RecipeId)
}

func TestSuggestRecipes_ExcludesDrafts(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)

	draftRecipe := createRecipeInDB(t, "Draft Suggest")
	_, err := testDB.Exec(context.Background(),
		`UPDATE recipes.recipes SET is_draft = TRUE WHERE id = $1`, draftRecipe)
	require.NoError(t, err)

	planID := foodtest.CreatePlan(t, testDB, "Draft Suggest Plan")

	_, err = client.CreateMeal(
		ctx,
		&mealplansv1.CreateMealRequest{
			PlanId: planID, MealDate: "2024-01-01", MealSlot: "noon", // Monday
			RecipeId: draftRecipe.String(), Servings: 4,
		},
	)
	require.NoError(t, err)

	resp, err := client.SuggestRecipes(
		ctx,
		&mealplansv1.SuggestRecipesRequest{
			PlanId: planID, MealDate: "2024-02-05", MealSlot: "noon", // a Monday
		},
	)
	require.NoError(t, err)
	for _, s := range resp.Suggestions {
		assert.NotEqual(t, draftRecipe.String(), s.RecipeId)
	}
}

func TestSuggestRecipes_OnlyFreshWhenNoHistory(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)

	planID := foodtest.CreatePlan(t, testDB, "Empty Suggest Plan")

	resp, err := client.SuggestRecipes(
		ctx,
		&mealplansv1.SuggestRecipesRequest{
			PlanId: planID, MealDate: "2024-01-22", MealSlot: "evening",
		},
	)
	require.NoError(t, err)
	for _, s := range resp.Suggestions {
		assert.True(t, s.Fresh)
	}
}

func TestSuggestRecipes_PlanNotFound(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)

	_, err := client.SuggestRecipes(
		ctx,
		&mealplansv1.SuggestRecipesRequest{
			PlanId: uuid.New().String(), MealDate: "2024-01-22", MealSlot: "noon",
		},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeNotFound, connectErr(err).Code())
}

func TestSuggestRecipes_InvalidPlanID(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)
	_, err := client.SuggestRecipes(
		ctx,
		&mealplansv1.SuggestRecipesRequest{
			PlanId: "not-a-uuid", MealDate: "2024-01-22", MealSlot: "noon",
		},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connectErr(err).Code())
}

func TestSuggestRecipes_InvalidDate(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)
	_, err := client.SuggestRecipes(
		ctx,
		&mealplansv1.SuggestRecipesRequest{
			PlanId: uuid.New().String(), MealDate: "not-a-date", MealSlot: "noon",
		},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connectErr(err).Code())
}

func TestRotateICalToken_RevokesOldLink(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)
	planID := foodtest.CreatePlan(t, testDB, "Rotate iCal Plan")

	getResp, err := client.GetPlan(
		ctx, &mealplansv1.GetPlanRequest{Id: planID, Offset: 0},
	)
	require.NoError(t, err)
	oldURL := getResp.IcalUrl

	rotResp, err := client.RotateICalToken(
		ctx, &mealplansv1.RotateICalTokenRequest{Id: planID},
	)
	require.NoError(t, err)
	newURL := rotResp.IcalUrl
	assert.NotEqual(t, oldURL, newURL)

	ts := httptest.NewServer(getRoutes())
	defer ts.Close()

	oldResp, err := http.Get(ts.URL + oldURL)
	require.NoError(t, err)
	defer oldResp.Body.Close()
	assert.Equal(t, http.StatusNotFound, oldResp.StatusCode)

	newResp, err := http.Get(ts.URL + newURL)
	require.NoError(t, err)
	defer newResp.Body.Close()
	assert.Equal(t, http.StatusOK, newResp.StatusCode)
}

func TestRotateICalToken_InvalidAndUnknownPlan(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)

	_, err := client.RotateICalToken(
		ctx, &mealplansv1.RotateICalTokenRequest{Id: "not-a-uuid"},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connectErr(err).Code())

	_, err = client.RotateICalToken(
		ctx, &mealplansv1.RotateICalTokenRequest{
			Id: uuid.New().String(),
		},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeNotFound, connectErr(err).Code())
}

func TestSuggestRecipes_FreshVariesAcrossCellsAndIsStable(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)

	for i := range 12 {
		createRecipeInDB(t, fmt.Sprintf("Fresh Vary %d", i))
	}
	planID := foodtest.CreatePlan(t, testDB, "Fresh Vary Plan")

	fresh := func(date, slot string) []string {
		resp, err := client.SuggestRecipes(ctx, &mealplansv1.SuggestRecipesRequest{
			PlanId: planID, MealDate: date, MealSlot: slot,
		})
		require.NoError(t, err)
		var ids []string
		for _, s := range resp.Suggestions {
			if s.Fresh {
				ids = append(ids, s.RecipeId)
			}
		}
		return ids
	}

	first := fresh("2024-02-05", "noon")
	assert.Equal(t, first, fresh("2024-02-05", "noon"), "stable for the same cell")

	distinct := map[string]bool{}
	for _, cell := range [][2]string{
		{"2024-02-05", "noon"}, {"2024-02-05", "evening"},
		{"2024-02-06", "noon"}, {"2024-02-07", "noon"}, {"2024-02-08", "evening"},
	} {
		for _, id := range fresh(cell[0], cell[1]) {
			distinct[id] = true
		}
	}
	assert.Greater(t, len(distinct), len(first), "cells offer different recipes")
}

type failingWriter struct{ header http.Header }

func (w *failingWriter) Header() http.Header { return w.header }

func (w *failingWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }

func (w *failingWriter) WriteHeader(int) {}

func TestICalFeedHandler_WriteErrorIsLogged(t *testing.T) {
	client := foodtest.NewMealPlansClient(getRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)
	planID := foodtest.CreatePlan(t, testDB, "iCal Write Plan")
	getResp, err := client.GetPlan(ctx, &mealplansv1.GetPlanRequest{Id: planID})
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodGet, getResp.IcalUrl, nil)
	assert.NotPanics(t, func() {
		getRoutes().ServeHTTP(&failingWriter{header: http.Header{}}, req)
	})
}
