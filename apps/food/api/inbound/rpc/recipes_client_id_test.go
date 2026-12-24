package rpc_test

import (
	"context"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/food/api/internal/foodtest"
	recipesv1 "tools.xdoubleu.com/gen/recipes/v1"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
)

func recipesUserCtx() context.Context {
	return foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: recipesUserID,
		},
	)
}

func deleteRecipeAfter(t *testing.T, id string) {
	t.Helper()
	t.Cleanup(func() {
		_, _ = testDB.Exec(
			context.Background(), "DELETE FROM recipes.recipes WHERE id = $1", id,
		)
	})
}

func TestCreateRecipe_ClientIDRepeatIsIdempotent(t *testing.T) {
	client := foodtest.NewRecipesClient(recipesGetRoutes())
	id := uuid.NewString()
	deleteRecipeAfter(t, id)
	req := &recipesv1.CreateRecipeRequest{
		Id:                id,
		Name:              "Offline soup",
		Steps:             []string{"Simmer"},
		BaseServings:      2,
		IngredientNames:   []string{"Water", "Salt"},
		IngredientAmounts: []float64{1, 0.5},
		IngredientUnits:   []string{"l", "tsp"},
	}

	first, err := client.CreateRecipe(recipesUserCtx(), req)
	require.NoError(t, err)
	second, err := client.CreateRecipe(recipesUserCtx(), req)
	require.NoError(t, err)

	assert.Equal(t, id, first.Recipe.Id)
	assert.Equal(t, id, second.Recipe.Id)

	got, err := client.GetRecipe(
		recipesUserCtx(), &recipesv1.GetRecipeRequest{Id: id},
	)
	require.NoError(t, err)
	assert.Len(t, got.Recipe.Ingredients, 2)

	var count int
	require.NoError(t, testDB.QueryRow(
		context.Background(),
		"SELECT count(*) FROM recipes.recipes WHERE id = $1", id,
	).Scan(&count))
	assert.Equal(t, 1, count)
}

func TestCreateRecipe_ClientIDOwnedByAnotherFamily(t *testing.T) {
	client := foodtest.NewRecipesClient(recipesGetRoutes())
	var id string
	require.NoError(t, testDB.QueryRow(context.Background(), `
		INSERT INTO recipes.recipes (user_id, family_id, name, instructions, base_servings)
		VALUES ('someone-else', gen_random_uuid(), 'Theirs', '', 2)
		RETURNING id::text`,
	).Scan(&id))
	deleteRecipeAfter(t, id)

	_, err := client.CreateRecipe(
		recipesUserCtx(),
		&recipesv1.CreateRecipeRequest{Id: id, Name: "Mine", BaseServings: 2},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeNotFound, recipesConnectErr(err).Code())
}

func TestCreateRecipe_InvalidClientID(t *testing.T) {
	client := foodtest.NewRecipesClient(recipesGetRoutes())
	_, err := client.CreateRecipe(
		recipesUserCtx(),
		&recipesv1.CreateRecipeRequest{Id: "nope", Name: "x", BaseServings: 2},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, recipesConnectErr(err).Code())
}

func TestCreateRecipe_ReplayKeepsLaterEdits(t *testing.T) {
	client := foodtest.NewRecipesClient(recipesGetRoutes())
	id := uuid.NewString()
	deleteRecipeAfter(t, id)
	create := &recipesv1.CreateRecipeRequest{
		Id:                id,
		Name:              "Draft stew",
		BaseServings:      2,
		IngredientNames:   []string{"Beans"},
		IngredientAmounts: []float64{1},
		IngredientUnits:   []string{"can"},
	}
	_, err := client.CreateRecipe(recipesUserCtx(), create)
	require.NoError(t, err)

	_, err = client.UpdateRecipe(
		recipesUserCtx(),
		&recipesv1.UpdateRecipeRequest{
			Id:                id,
			Name:              "Stew",
			BaseServings:      2,
			IngredientNames:   []string{"Lentils", "Carrot"},
			IngredientAmounts: []float64{2, 1},
			IngredientUnits:   []string{"cup", ""},
		},
	)
	require.NoError(t, err)

	replayed, err := client.CreateRecipe(recipesUserCtx(), create)
	require.NoError(t, err)
	assert.Equal(t, "Stew", replayed.Recipe.Name)
	assert.Len(t, replayed.Recipe.Ingredients, 2)
}
