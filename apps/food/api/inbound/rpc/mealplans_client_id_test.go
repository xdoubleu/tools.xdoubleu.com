package rpc_test

import (
	"context"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/food/api/internal/mealplans/mealplanstest"
	mealplansv1 "tools.xdoubleu.com/gen/mealplans/v1"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
)

func userCtx() context.Context {
	return mealplanstest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: userID,
		},
	)
}

func customMeal(planID, id string) *mealplansv1.CreateMealRequest {
	return &mealplansv1.CreateMealRequest{
		Id:         id,
		PlanId:     planID,
		MealDate:   time.Now().Format("2006-01-02"),
		MealSlot:   "evening",
		CustomName: "Offline pasta",
		Servings:   2,
	}
}

func TestCreateMeal_ClientIDRepeatIsIdempotent(t *testing.T) {
	client := mealplanstest.NewClient(getRoutes())
	planID := mealplanstest.CreatePlan(t, testDB, "Offline Plan")
	id := uuid.NewString()

	for range 2 {
		_, err := client.CreateMeal(userCtx(), customMeal(planID, id))
		require.NoError(t, err)
	}

	got, err := client.GetPlan(userCtx(), &mealplansv1.GetPlanRequest{Id: planID})
	require.NoError(t, err)
	require.Len(t, got.Plan.Meals, 1)
	assert.Equal(t, id, got.Plan.Meals[0].Id)
}

func TestCreateMeal_ClientIDReplayKeepsLaterEdits(t *testing.T) {
	client := mealplanstest.NewClient(getRoutes())
	planID := mealplanstest.CreatePlan(t, testDB, "Offline Edit Plan")
	id := uuid.NewString()

	_, err := client.CreateMeal(userCtx(), customMeal(planID, id))
	require.NoError(t, err)
	update := &mealplansv1.UpdateMealRequest{
		PlanId: planID, MealId: id, CustomName: "Renamed", Servings: 4,
	}
	_, err = client.UpdateMeal(userCtx(), update)
	require.NoError(t, err)
	_, err = client.CreateMeal(userCtx(), customMeal(planID, id))
	require.NoError(t, err)

	got, err := client.GetPlan(userCtx(), &mealplansv1.GetPlanRequest{Id: planID})
	require.NoError(t, err)
	require.Len(t, got.Plan.Meals, 1)
	assert.Equal(t, "Renamed", got.Plan.Meals[0].CustomName)
	assert.Equal(t, int32(4), got.Plan.Meals[0].Servings)
}

func TestCreateMeal_ClientIDOnAnotherPlan(t *testing.T) {
	client := mealplanstest.NewClient(getRoutes())
	first := mealplanstest.CreatePlan(t, testDB, "First Plan")
	second := mealplanstest.CreatePlan(t, testDB, "Second Plan")
	id := uuid.NewString()

	_, err := client.CreateMeal(userCtx(), customMeal(first, id))
	require.NoError(t, err)
	_, err = client.CreateMeal(userCtx(), customMeal(second, id))
	require.Error(t, err)
	assert.Equal(t, connect.CodeNotFound, connectErr(err).Code())
}

func TestCreateMeal_InvalidClientID(t *testing.T) {
	client := mealplanstest.NewClient(getRoutes())
	planID := mealplanstest.CreatePlan(t, testDB, "Invalid ID Plan")

	_, err := client.CreateMeal(userCtx(), customMeal(planID, "nope"))
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connectErr(err).Code())
}
