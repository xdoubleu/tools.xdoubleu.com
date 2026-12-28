package rpc_test

import (
	"context"
	"errors"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/food/api/internal/foodtest"
	recipesv1 "tools.xdoubleu.com/gen/recipes/v1"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
)

func recipesConnectErr(err error) *connect.Error {
	target := &connect.Error{}
	_ = errors.As(err, &target)
	return target
}

func TestListRecipes_Empty(t *testing.T) {
	client := foodtest.NewRecipesClient(recipesGetRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: recipesUserID,
		},
	)

	// The tests of all three subjects share one database.
	for _, table := range []string{"mealplans.plans", "recipes.recipes"} {
		_, err := testDB.Exec(context.Background(), "DELETE FROM "+table)
		require.NoError(t, err)
	}

	resp, err := client.ListRecipes(
		ctx,
		&recipesv1.ListRecipesRequest{},
	)
	require.NoError(t, err)
	assert.Equal(t, 0, len(resp.Recipes))
}

func TestCreateRecipe_Success(t *testing.T) {
	client := foodtest.NewRecipesClient(recipesGetRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: recipesUserID,
		},
	)

	resp, err := client.CreateRecipe(
		ctx,
		&recipesv1.CreateRecipeRequest{
			Name:              "Pasta Carbonara",
			Steps:             []string{"Boil water", "Cook pasta", "Mix eggs"},
			BaseServings:      4,
			IngredientNames:   []string{"Pasta", "Eggs", "Bacon"},
			IngredientAmounts: []float64{400, 4, 200},
			IngredientUnits:   []string{"g", "", "g"},
		},
	)
	require.NoError(t, err)
	assert.Equal(t, "Pasta Carbonara", resp.Recipe.Name)
	assert.Equal(t, int32(4), resp.Recipe.BaseServings)
	assert.Equal(t, 3, len(resp.Recipe.Ingredients))
	assert.Equal(t, recipesUserID, resp.Recipe.UserId)
}

func TestGetRecipe_Success(t *testing.T) {
	client := foodtest.NewRecipesClient(recipesGetRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: recipesUserID,
		},
	)

	createResp, err := client.CreateRecipe(
		ctx,
		&recipesv1.CreateRecipeRequest{
			Name:              "Test Recipe",
			Steps:             []string{"Step 1", "Step 2"},
			BaseServings:      2,
			IngredientNames:   []string{"Ingredient 1"},
			IngredientAmounts: []float64{1},
			IngredientUnits:   []string{"cup"},
		},
	)
	require.NoError(t, err)

	getResp, err := client.GetRecipe(
		ctx,
		&recipesv1.GetRecipeRequest{
			Id: createResp.Recipe.Id,
		},
	)
	require.NoError(t, err)
	assert.Equal(t, "Test Recipe", getResp.Recipe.Name)
	assert.Equal(t, int32(2), getResp.Servings)
	assert.True(t, getResp.IsOwner)
}

func TestGetRecipe_WithServingScale(t *testing.T) {
	client := foodtest.NewRecipesClient(recipesGetRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: recipesUserID,
		},
	)

	createResp, err := client.CreateRecipe(
		ctx,
		&recipesv1.CreateRecipeRequest{
			Name:              "Scaling Test",
			Steps:             []string{"Mix well"},
			BaseServings:      2,
			IngredientNames:   []string{"Flour"},
			IngredientAmounts: []float64{2},
			IngredientUnits:   []string{"cups"},
		},
	)
	require.NoError(t, err)

	getResp, err := client.GetRecipe(
		ctx,
		&recipesv1.GetRecipeRequest{
			Id: createResp.Recipe.Id, Servings: 4,
		},
	)
	require.NoError(t, err)
	assert.Equal(t, int32(4), getResp.Servings)
	assert.Equal(t, 1, len(getResp.ScaledIngredients))
	assert.Equal(t, "4", getResp.ScaledIngredients[0].Amount)
}

// TestGetRecipe_OtherFamilyDenied: a recipe in another family is inaccessible.
func TestGetRecipe_OtherFamilyDenied(t *testing.T) {
	client := foodtest.NewRecipesClient(recipesGetRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: recipesUserID,
		},
	)

	var recipeID string
	err := testDB.QueryRow(context.Background(), `
		INSERT INTO recipes.recipes (user_id, family_id, name, instructions, base_servings)
		VALUES ('no-access-owner', gen_random_uuid(), 'Hidden Dish', 'mix', 2)
		RETURNING id::text`,
	).Scan(&recipeID)
	require.NoError(t, err)

	_, err = client.GetRecipe(
		ctx, &recipesv1.GetRecipeRequest{Id: recipeID},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodePermissionDenied, recipesConnectErr(err).Code())
}

func TestGetRecipe_NotFound(t *testing.T) {
	client := foodtest.NewRecipesClient(recipesGetRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: recipesUserID,
		},
	)

	_, err := client.GetRecipe(ctx, &recipesv1.GetRecipeRequest{
		Id: uuid.New().String(),
	})
	require.Error(t, err)
	assert.Equal(t, connect.CodeNotFound, recipesConnectErr(err).Code())
}

func TestUpdateRecipe_Success(t *testing.T) {
	client := foodtest.NewRecipesClient(recipesGetRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: recipesUserID,
		},
	)

	createResp, err := client.CreateRecipe(
		ctx,
		&recipesv1.CreateRecipeRequest{
			Name:              "Original Name",
			Steps:             []string{"Do something"},
			BaseServings:      2,
			IngredientNames:   []string{"Ingredient"},
			IngredientAmounts: []float64{1},
			IngredientUnits:   []string{""},
		},
	)
	require.NoError(t, err)
	recipeID := createResp.Recipe.Id

	_, err = client.UpdateRecipe(ctx, &recipesv1.UpdateRecipeRequest{
		Id:                recipeID,
		Name:              "Updated Name",
		Steps:             []string{"Do something else"},
		BaseServings:      4,
		IngredientNames:   []string{"Ingredient"},
		IngredientAmounts: []float64{2},
		IngredientUnits:   []string{""},
	})
	require.NoError(t, err)

	getResp, err := client.GetRecipe(
		ctx,
		&recipesv1.GetRecipeRequest{
			Id: recipeID,
		},
	)
	require.NoError(t, err)
	assert.Equal(t, "Updated Name", getResp.Recipe.Name)
	assert.Equal(t, int32(4), getResp.Recipe.BaseServings)
}

func TestDeleteRecipe_Success(t *testing.T) {
	client := foodtest.NewRecipesClient(recipesGetRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: recipesUserID,
		},
	)

	createResp, err := client.CreateRecipe(
		ctx,
		&recipesv1.CreateRecipeRequest{
			Name:         "To Delete",
			Steps:        []string{"Delete me"},
			BaseServings: 2,
		},
	)
	require.NoError(t, err)
	recipeID := createResp.Recipe.Id

	_, err = client.DeleteRecipe(ctx, &recipesv1.DeleteRecipeRequest{
		Id: recipeID,
	})
	require.NoError(t, err)

	_, err = client.GetRecipe(
		ctx,
		&recipesv1.GetRecipeRequest{Id: recipeID},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeNotFound, recipesConnectErr(err).Code())
}

func TestCreateRecipe_WithBatchServings(t *testing.T) {
	client := foodtest.NewRecipesClient(recipesGetRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: recipesUserID,
		},
	)

	batchServings := int32(10)
	resp, err := client.CreateRecipe(
		ctx,
		&recipesv1.CreateRecipeRequest{
			Name:          "Batch Chili",
			Steps:         []string{"Cook everything"},
			BaseServings:  2,
			BatchServings: &batchServings,
		},
	)
	require.NoError(t, err)
	require.NotNil(t, resp.Recipe.BatchServings)
	assert.Equal(t, int32(10), *resp.Recipe.BatchServings)
}

func TestUpdateRecipe_WithBatchServings(t *testing.T) {
	client := foodtest.NewRecipesClient(recipesGetRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: recipesUserID,
		},
	)

	createResp, err := client.CreateRecipe(
		ctx,
		&recipesv1.CreateRecipeRequest{
			Name:         "Batch Recipe",
			Steps:        []string{"Step 1"},
			BaseServings: 2,
		},
	)
	require.NoError(t, err)
	assert.Nil(t, createResp.Recipe.BatchServings)

	recipeID := createResp.Recipe.Id
	batchServings := int32(8)
	_, err = client.UpdateRecipe(ctx, &recipesv1.UpdateRecipeRequest{
		Id:            recipeID,
		Name:          "Batch Recipe",
		Steps:         []string{"Step 1"},
		BaseServings:  2,
		BatchServings: &batchServings,
	})
	require.NoError(t, err)

	getResp, err := client.GetRecipe(
		ctx,
		&recipesv1.GetRecipeRequest{Id: recipeID},
	)
	require.NoError(t, err)
	require.NotNil(t, getResp.Recipe.BatchServings)
	assert.Equal(t, int32(8), *getResp.Recipe.BatchServings)
}

func TestCreateRecipe_WithIsDraft(t *testing.T) {
	client := foodtest.NewRecipesClient(recipesGetRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: recipesUserID,
		},
	)

	resp, err := client.CreateRecipe(
		ctx,
		&recipesv1.CreateRecipeRequest{
			Name:         "Untested Stew",
			Steps:        []string{"Cook and hope"},
			BaseServings: 2,
			IsDraft:      true,
		},
	)
	require.NoError(t, err)
	assert.True(t, resp.Recipe.IsDraft)
}

func TestUpdateRecipe_TogglesIsDraft(t *testing.T) {
	client := foodtest.NewRecipesClient(recipesGetRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: recipesUserID,
		},
	)

	createResp, err := client.CreateRecipe(
		ctx,
		&recipesv1.CreateRecipeRequest{
			Name:         "Draft Recipe",
			Steps:        []string{"Step 1"},
			BaseServings: 2,
			IsDraft:      true,
		},
	)
	require.NoError(t, err)
	assert.True(t, createResp.Recipe.IsDraft)

	recipeID := createResp.Recipe.Id
	_, err = client.UpdateRecipe(ctx, &recipesv1.UpdateRecipeRequest{
		Id:           recipeID,
		Name:         "Draft Recipe",
		Steps:        []string{"Step 1"},
		BaseServings: 2,
		IsDraft:      false,
	})
	require.NoError(t, err)

	getResp, err := client.GetRecipe(
		ctx,
		&recipesv1.GetRecipeRequest{Id: recipeID},
	)
	require.NoError(t, err)
	assert.False(t, getResp.Recipe.IsDraft)
}

func TestUpdateRecipe_ClearBatchServings(t *testing.T) {
	client := foodtest.NewRecipesClient(recipesGetRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: recipesUserID,
		},
	)

	batchServings := int32(12)
	createResp, err := client.CreateRecipe(
		ctx,
		&recipesv1.CreateRecipeRequest{
			Name:          "Was Batch",
			Steps:         []string{"Step"},
			BaseServings:  2,
			BatchServings: &batchServings,
		},
	)
	require.NoError(t, err)
	recipeID := createResp.Recipe.Id

	_, err = client.UpdateRecipe(ctx, &recipesv1.UpdateRecipeRequest{
		Id:           recipeID,
		Name:         "Was Batch",
		Steps:        []string{"Step"},
		BaseServings: 2,
		// BatchServings intentionally omitted to clear it
	})
	require.NoError(t, err)

	getResp, err := client.GetRecipe(
		ctx,
		&recipesv1.GetRecipeRequest{Id: recipeID},
	)
	require.NoError(t, err)
	assert.Nil(t, getResp.Recipe.BatchServings)
}

func TestListRecipes_WithItems(t *testing.T) {
	client := foodtest.NewRecipesClient(recipesGetRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: recipesUserID,
		},
	)

	_, err := client.CreateRecipe(
		ctx,
		&recipesv1.CreateRecipeRequest{
			Name: "Listed Recipe", Steps: []string{"step"}, BaseServings: 2,
		},
	)
	require.NoError(t, err)

	_, err = client.CreateRecipe(
		ctx,
		&recipesv1.CreateRecipeRequest{
			Name:         "Listed Draft",
			Steps:        []string{"step"},
			BaseServings: 2,
			IsDraft:      true,
		},
	)
	require.NoError(t, err)

	resp, err := client.ListRecipes(
		ctx,
		&recipesv1.ListRecipesRequest{Limit: 1000},
	)
	require.NoError(t, err)
	assert.NotEmpty(t, resp.Recipes)

	drafts := map[string]bool{}
	for _, r := range resp.Recipes {
		drafts[r.Name] = r.IsDraft
	}
	assert.True(t, drafts["Listed Draft"])
	assert.False(t, drafts["Listed Recipe"])
}

// TestListRecipes_OmitsInstructions: the list query never selects the wide
// instructions column, while GetRecipe
// still returns it.
func TestListRecipes_OmitsInstructions(t *testing.T) {
	client := foodtest.NewRecipesClient(recipesGetRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ID: recipesUserID}, //nolint:exhaustruct // only ID needed
	)

	created, err := client.CreateRecipe(
		ctx,
		&recipesv1.CreateRecipeRequest{
			Name:         "Listed Without Steps",
			Steps:        []string{"chop the onions", "fry them"},
			BaseServings: 2,
		},
	)
	require.NoError(t, err)
	require.Equal(t, "chop the onions\nfry them", created.Recipe.Instructions)

	list, err := client.ListRecipes(
		ctx, &recipesv1.ListRecipesRequest{Limit: 1000},
	)
	require.NoError(t, err)
	var listed *recipesv1.Recipe
	for _, r := range list.Recipes {
		if r.Id == created.Recipe.Id {
			listed = r
		}
	}
	require.NotNil(t, listed, "created recipe should be listed")
	assert.Empty(t, listed.Instructions)
	assert.Equal(t, "Listed Without Steps", listed.Name)
	assert.Equal(t, int32(2), listed.BaseServings)

	got, err := client.GetRecipe(
		ctx, &recipesv1.GetRecipeRequest{Id: created.Recipe.Id},
	)
	require.NoError(t, err)
	assert.Equal(t, "chop the onions\nfry them", got.Recipe.Instructions)
}

// TestListRecipes_Pagination checks Limit/Offset/HasMore. Names sort last so
// the new rows are contiguous in the shared fixture.
func TestListRecipes_Pagination(t *testing.T) {
	client := foodtest.NewRecipesClient(recipesGetRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ID: recipesUserID}, //nolint:exhaustruct // only ID needed
	)

	baseline, err := client.ListRecipes(
		ctx, &recipesv1.ListRecipesRequest{Limit: 1000},
	)
	require.NoError(t, err)
	existing := int32(len(baseline.Recipes))

	for _, name := range []string{
		"zzz_paginated_one", "zzz_paginated_two", "zzz_paginated_three",
	} {
		_, err = client.CreateRecipe(
			ctx,
			&recipesv1.CreateRecipeRequest{
				Name: name, Steps: []string{"step"}, BaseServings: 2,
			},
		)
		require.NoError(t, err)
	}

	firstPage, err := client.ListRecipes(
		ctx, &recipesv1.ListRecipesRequest{
			Limit: 2, Offset: existing,
		},
	)
	require.NoError(t, err)
	assert.Len(t, firstPage.Recipes, 2)
	assert.True(t, firstPage.HasMore)

	secondPage, err := client.ListRecipes(
		ctx, &recipesv1.ListRecipesRequest{
			Limit: 2, Offset: existing + 2,
		},
	)
	require.NoError(t, err)
	assert.Len(t, secondPage.Recipes, 1)
	assert.False(t, secondPage.HasMore)
}

func TestDeleteRecipe_NotFound(t *testing.T) {
	client := foodtest.NewRecipesClient(recipesGetRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: recipesUserID,
		},
	)

	_, err := client.DeleteRecipe(
		ctx,
		&recipesv1.DeleteRecipeRequest{
			Id: uuid.New().String(),
		},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeNotFound, recipesConnectErr(err).Code())
}

// TestRecipesFamilyMember_GrantsAccess stages another user's recipe and family
// membership via SQL (mock auth is always userID), then checks access.
func TestRecipesFamilyMember_GrantsAccess(t *testing.T) {
	client := foodtest.NewRecipesClient(recipesGetRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: recipesUserID,
		},
	)

	const familyMember = "family-member-1"
	familyID, err := familyRepo.EnsureFamily(context.Background(), recipesUserID)
	require.NoError(t, err)
	_, err = testDB.Exec(context.Background(), `
		INSERT INTO global.family_members (user_id, family_id)
		VALUES ($1, $2)
		ON CONFLICT (user_id) DO UPDATE SET family_id = EXCLUDED.family_id`,
		familyMember, familyID,
	)
	require.NoError(t, err)

	var recipeID string
	err = testDB.QueryRow(context.Background(), `
		INSERT INTO recipes.recipes (user_id, family_id, name, instructions, base_servings)
		VALUES ($1, $2, 'Family Member Dish', 'mix', 2)
		RETURNING id::text`,
		familyMember, familyID,
	).Scan(&recipeID)
	require.NoError(t, err)

	listResp, err := client.ListRecipes(
		ctx, &recipesv1.ListRecipesRequest{},
	)
	require.NoError(t, err)
	var inList bool
	for _, r := range listResp.Recipes {
		if r.Id == recipeID {
			inList = true
		}
	}
	assert.True(t, inList, "family member's recipe should appear in userID's list")

	// Full edit rights, but ownership stays with the creator.
	getResp, err := client.GetRecipe(
		ctx, &recipesv1.GetRecipeRequest{Id: recipeID},
	)
	require.NoError(t, err)
	assert.False(t, getResp.IsOwner)
	assert.True(t, getResp.CanEdit)

	_, err = client.UpdateRecipe(
		ctx, &recipesv1.UpdateRecipeRequest{
			Id: recipeID, Name: "Edited By Family Member",
			Steps: []string{"new"}, BaseServings: 3,
		},
	)
	require.NoError(t, err)
}

func TestUpdateRecipe_NotFound(t *testing.T) {
	client := foodtest.NewRecipesClient(recipesGetRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: recipesUserID,
		},
	)
	_, err := client.UpdateRecipe(
		ctx,
		&recipesv1.UpdateRecipeRequest{
			Id: uuid.New().
				String(),
			Name: "ghost", Steps: []string{"s"}, BaseServings: 1,
		},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeNotFound, recipesConnectErr(err).Code())
}

func TestGetRecipe_InvalidID(t *testing.T) {
	client := foodtest.NewRecipesClient(recipesGetRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: recipesUserID,
		},
	)
	_, err := client.GetRecipe(
		ctx,
		&recipesv1.GetRecipeRequest{Id: "not-a-uuid"},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, recipesConnectErr(err).Code())
}

func TestUpdateRecipe_InvalidID(t *testing.T) {
	client := foodtest.NewRecipesClient(recipesGetRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: recipesUserID,
		},
	)
	_, err := client.UpdateRecipe(
		ctx,
		&recipesv1.UpdateRecipeRequest{
			Id: "not-a-uuid", Name: "x", Steps: []string{"s"}, BaseServings: 1,
		},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, recipesConnectErr(err).Code())
}

func TestDeleteRecipe_InvalidID(t *testing.T) {
	client := foodtest.NewRecipesClient(recipesGetRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ //nolint:exhaustruct // only ID needed
			ID: recipesUserID,
		},
	)
	_, err := client.DeleteRecipe(
		ctx,
		&recipesv1.DeleteRecipeRequest{Id: "not-a-uuid"},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, recipesConnectErr(err).Code())
}

func TestRecipeCategories_CreateUpdateFilter(t *testing.T) {
	client := foodtest.NewRecipesClient(recipesGetRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ID: recipesUserID}, //nolint:exhaustruct // only ID needed
	)

	created, err := client.CreateRecipe(ctx, &recipesv1.CreateRecipeRequest{
		Name: "Cat Soup", Steps: []string{"boil"}, BaseServings: 2,
		MealType: "light_meal", Effort: "low",
	})
	require.NoError(t, err)
	assert.Equal(t, "light_meal", created.Recipe.MealType)
	assert.Equal(t, "low", created.Recipe.Effort)

	filtered, err := client.ListRecipes(ctx, &recipesv1.ListRecipesRequest{
		Limit: 1000, MealType: "light_meal", Effort: "low",
	})
	require.NoError(t, err)
	var found bool
	for _, r := range filtered.Recipes {
		assert.Equal(t, "light_meal", r.MealType)
		assert.Equal(t, "low", r.Effort)
		found = found || r.Id == created.Recipe.Id
	}
	assert.True(t, found)

	_, err = client.UpdateRecipe(ctx, &recipesv1.UpdateRecipeRequest{
		Id: created.Recipe.Id, Name: "Cat Soup", Steps: []string{"boil"},
		BaseServings: 2, MealType: "main_meal", Effort: "high",
	})
	require.NoError(t, err)

	got, err := client.GetRecipe(
		ctx,
		&recipesv1.GetRecipeRequest{Id: created.Recipe.Id},
	)
	require.NoError(t, err)
	assert.Equal(t, "main_meal", got.Recipe.MealType)
	assert.Equal(t, "high", got.Recipe.Effort)

	stale, err := client.ListRecipes(ctx, &recipesv1.ListRecipesRequest{
		Limit: 1000, MealType: "light_meal",
	})
	require.NoError(t, err)
	for _, r := range stale.Recipes {
		assert.NotEqual(t, created.Recipe.Id, r.Id)
	}
}

func TestRecipeCategories_InvalidValues(t *testing.T) {
	client := foodtest.NewRecipesClient(recipesGetRoutes())
	ctx := foodtest.WithUser(
		context.Background(),
		&shareddomain.User{ID: recipesUserID}, //nolint:exhaustruct // only ID needed
	)

	_, err := client.CreateRecipe(ctx, &recipesv1.CreateRecipeRequest{
		Name: "Bad", BaseServings: 2, MealType: "dessert",
	})
	assert.Equal(t, connect.CodeInvalidArgument, recipesConnectErr(err).Code())

	_, err = client.ListRecipes(ctx, &recipesv1.ListRecipesRequest{Effort: "medium"})
	assert.Equal(t, connect.CodeInvalidArgument, recipesConnectErr(err).Code())
}
